package openai

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/logger"
	"github.com/songquanpeng/one-api/relay/meta"
	"github.com/songquanpeng/one-api/relay/model"
)

// ResponsesDoResponse dispatches Responses API response handling based on stream mode.
func ResponsesDoResponse(c *gin.Context, resp *http.Response, meta *meta.Meta) (usage *model.Usage, err *model.ErrorWithStatusCode) {
	if meta.IsStream {
		usage, err = ResponsesStreamHandler(c, resp, meta)
	} else {
		usage, err = ResponsesHandler(c, resp, meta)
	}
	return
}

// ResponsesStreamHandler handles streaming Responses API responses.
// It forwards all SSE events to the client while extracting usage for billing.
func ResponsesStreamHandler(c *gin.Context, resp *http.Response, meta *meta.Meta) (*model.Usage, *model.ErrorWithStatusCode) {
	responseText := ""
	var usage *model.Usage

	common.SetEventStreamHeaders(c)

	reader := bufio.NewReader(resp.Body)
	for {
		line, err := readResponsesStreamLine(reader)
		if err != nil {
			if err == io.EOF {
				break
			}
			logger.SysError("error reading responses stream: " + err.Error())
			_ = resp.Body.Close()
			return nil, ErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
		}

		// Write raw line to client
		c.Writer.Write([]byte(line + "\n"))

		// Parse data lines for usage extraction
		if strings.HasPrefix(line, "data: ") {
			dataStr := line[len("data: "):]
			if dataStr == "[DONE]" {
				c.Writer.Flush()
				continue
			}

			var event ResponsesStreamEvent
			if err := json.Unmarshal([]byte(dataStr), &event); err != nil {
				c.Writer.Flush()
				continue
			}

			switch event.Type {
			case "response.output_text.delta":
				responseText += event.Delta
			case "response.completed":
				if event.Response != nil && event.Response.Usage.TotalTokens > 0 {
					usage = &model.Usage{
						PromptTokens:     event.Response.Usage.InputTokens,
						CompletionTokens: event.Response.Usage.OutputTokens,
						TotalTokens:      event.Response.Usage.TotalTokens,
					}
				}
			}
		}
		c.Writer.Flush()
	}

	if err := resp.Body.Close(); err != nil {
		return nil, ErrorWrapper(err, "close_response_body_failed", http.StatusInternalServerError)
	}

	// Fallback: estimate usage if not received from upstream
	if usage == nil || usage.TotalTokens == 0 {
		usage = ResponseText2Usage(responseText, meta.ActualModelName, meta.PromptTokens)
	}

	return usage, nil
}

func readResponsesStreamLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadBytes('\n')
	if err != nil {
		if err == io.EOF && len(line) > 0 {
			return strings.TrimRight(string(line), "\r\n"), nil
		}
		return "", err
	}
	return strings.TrimRight(string(bytes.TrimSuffix(line, []byte{'\n'})), "\r"), nil
}

// ResponsesHandler handles non-streaming Responses API responses.
// It forwards the complete response to the client while extracting usage for billing.
func ResponsesHandler(c *gin.Context, resp *http.Response, meta *meta.Meta) (*model.Usage, *model.ErrorWithStatusCode) {
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, ErrorWrapper(err, "read_response_body_failed", http.StatusInternalServerError)
	}
	resp.Body.Close()

	var apiResp ResponsesAPIResponse
	if err := json.Unmarshal(responseBody, &apiResp); err != nil {
		return nil, ErrorWrapper(err, "unmarshal_response_body_failed", http.StatusInternalServerError)
	}

	if apiResp.Error.Type != "" {
		return nil, &model.ErrorWithStatusCode{
			Error:      apiResp.Error,
			StatusCode: resp.StatusCode,
		}
	}

	// Copy response headers and forward body
	for k, v := range resp.Header {
		c.Writer.Header().Set(k, v[0])
	}
	c.Writer.WriteHeader(resp.StatusCode)
	c.Writer.Write(responseBody)

	// Extract usage
	usage := &model.Usage{
		PromptTokens:     apiResp.Usage.InputTokens,
		CompletionTokens: apiResp.Usage.OutputTokens,
		TotalTokens:      apiResp.Usage.TotalTokens,
	}

	// Fallback: estimate from output text if usage is zero
	if usage.TotalTokens == 0 {
		outputText := extractResponsesOutputText(apiResp.Output)
		if outputText != "" {
			usage = ResponseText2Usage(outputText, meta.ActualModelName, meta.PromptTokens)
		}
	}

	return usage, nil
}

// extractResponsesOutputText extracts all text content from output items.
func extractResponsesOutputText(output []ResponsesOutputItem) string {
	var sb strings.Builder
	for _, item := range output {
		for _, part := range item.Content {
			if part.Type == "output_text" {
				sb.WriteString(part.Text)
			}
		}
	}
	return sb.String()
}
