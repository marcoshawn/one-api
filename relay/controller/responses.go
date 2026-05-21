package controller

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/common"
	"github.com/songquanpeng/one-api/common/logger"
	"github.com/songquanpeng/one-api/relay"
	"github.com/songquanpeng/one-api/relay/adaptor/openai"
	"github.com/songquanpeng/one-api/relay/apitype"
	"github.com/songquanpeng/one-api/relay/billing"
	billingratio "github.com/songquanpeng/one-api/relay/billing/ratio"
	"github.com/songquanpeng/one-api/relay/meta"
	relaymodel "github.com/songquanpeng/one-api/relay/model"
)

// RelayResponsesHelper handles OpenAI Responses API requests.
// It transparently forwards the request body to the upstream and extracts
// usage information for billing.
func RelayResponsesHelper(c *gin.Context) *relaymodel.ErrorWithStatusCode {
	ctx := c.Request.Context()
	metaObj := meta.GetByContext(c)

	// Read and cache raw request body
	requestBody, err := common.GetRequestBody(c)
	if err != nil {
		logger.Errorf(ctx, "GetRequestBody failed: %s", err.Error())
		return openai.ErrorWrapper(err, "read_request_body_failed", http.StatusBadRequest)
	}

	// Parse lightweight request to extract model, input, stream, max_output_tokens
	var apiRequest openai.ResponsesAPIRequest
	if err := json.Unmarshal(requestBody, &apiRequest); err != nil {
		logger.Errorf(ctx, "unmarshal responses request failed: %s", err.Error())
		return openai.ErrorWrapper(err, "invalid_request_body", http.StatusBadRequest)
	}

	if apiRequest.Model == "" {
		return openai.ErrorWrapper(fmt.Errorf("model is required"), "model_required", http.StatusBadRequest)
	}

	metaObj.IsStream = apiRequest.Stream

	// Map model name
	metaObj.OriginModelName = apiRequest.Model
	apiRequest.Model, _ = getMappedModelName(apiRequest.Model, metaObj.ModelMapping)
	metaObj.ActualModelName = apiRequest.Model

	if err := validateResponsesAPIType(metaObj.APIType); err != nil {
		return openai.ErrorWrapper(err, "unsupported_responses_channel", http.StatusBadRequest)
	}

	// Get model ratio & group ratio
	modelRatio := billingratio.GetModelRatio(apiRequest.Model, metaObj.ChannelType)
	groupRatio := billingratio.GetGroupRatio(metaObj.Group)
	ratio := modelRatio * groupRatio

	// Count prompt tokens from input
	promptTokens := countPromptTokensFromResponsesRequest(apiRequest)
	metaObj.PromptTokens = promptTokens

	// Create a temporary GeneralOpenAIRequest to reuse preConsumeQuota
	textRequest := &relaymodel.GeneralOpenAIRequest{
		Model:     apiRequest.Model,
		MaxTokens: apiRequest.MaxOutputTokens,
	}
	preConsumedQuota, bizErr := preConsumeQuota(ctx, textRequest, promptTokens, ratio, metaObj)
	if bizErr != nil {
		logger.Warnf(ctx, "preConsumeQuota failed: %+v", *bizErr)
		return bizErr
	}

	// Get adaptor
	adaptor := relay.GetAdaptor(metaObj.APIType)
	if adaptor == nil {
		return openai.ErrorWrapper(fmt.Errorf("invalid api type: %d", metaObj.APIType), "invalid_api_type", http.StatusBadRequest)
	}
	adaptor.Init(metaObj)

	// Forward raw request body
	requestBody, err = buildMappedResponsesRequestBody(requestBody, apiRequest.Model)
	if err != nil {
		logger.Errorf(ctx, "build mapped responses request body failed: %s", err.Error())
		return openai.ErrorWrapper(err, "build_mapped_request_body_failed", http.StatusInternalServerError)
	}

	resp, err := adaptor.DoRequest(c, metaObj, bytes.NewBuffer(requestBody))
	if err != nil {
		logger.Errorf(ctx, "DoRequest failed: %s", err.Error())
		return openai.ErrorWrapper(err, "do_request_failed", http.StatusInternalServerError)
	}
	if isErrorHappened(metaObj, resp) {
		billing.ReturnPreConsumedQuota(ctx, preConsumedQuota, metaObj.TokenId)
		return RelayErrorHandler(resp)
	}

	// Do response
	usage, respErr := adaptor.DoResponse(c, resp, metaObj)
	if respErr != nil {
		logger.Errorf(ctx, "respErr is not nil: %+v", respErr)
		billing.ReturnPreConsumedQuota(ctx, preConsumedQuota, metaObj.TokenId)
		return respErr
	}

	// Post-consume quota
	postConsumeQuota(ctx, usage, metaObj, textRequest, ratio, preConsumedQuota, modelRatio, groupRatio, false)
	return nil
}

func validateResponsesAPIType(apiType int) error {
	switch apiType {
	case apitype.OpenAI:
		return nil
	default:
		return errors.New("responses API is only supported for OpenAI-compatible channels")
	}
}

func buildMappedResponsesRequestBody(rawRequestBody []byte, mappedModel string) ([]byte, error) {
	var requestBodyMap map[string]any
	if err := json.Unmarshal(rawRequestBody, &requestBodyMap); err != nil {
		return nil, err
	}
	requestBodyMap["model"] = mappedModel
	return json.Marshal(requestBodyMap)
}

func countPromptTokensFromResponsesRequest(request openai.ResponsesAPIRequest) int {
	total := 0
	if request.Instructions != "" {
		total += openai.CountTokenText(request.Instructions, request.Model)
	}
	total += countPromptTokensFromResponsesInput(request.Input, request.Model)
	return total
}

// countPromptTokensFromResponsesInput counts prompt tokens from the Responses API input field.
// Input can be a string or an array of message-like objects.
func countPromptTokensFromResponsesInput(input any, modelName string) int {
	if input == nil {
		return 0
	}

	switch v := input.(type) {
	case string:
		return openai.CountTokenText(v, modelName)
	case []any:
		var messages []relaymodel.Message
		for _, item := range v {
			msgMap, ok := item.(map[string]any)
			if !ok {
				continue
			}

			msg := relaymodel.Message{}
			if role, ok := msgMap["role"].(string); ok {
				msg.Role = role
			}
			msg.Content = parseResponsesMessageContent(msgMap["content"])
			messages = append(messages, msg)
		}
		if len(messages) > 0 {
			return openai.CountTokenMessages(messages, modelName)
		}
	}
	return 0
}

func parseResponsesMessageContent(content any) any {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		parts := make([]any, 0, len(v))
		for _, item := range v {
			partMap, ok := item.(map[string]any)
			if !ok {
				continue
			}

			partType, _ := partMap["type"].(string)
			if textValue, ok := partMap["text"].(string); ok {
				switch {
				case strings.Contains(partType, "text"):
					parts = append(parts, map[string]any{
						"type": "text",
						"text": textValue,
					})
				}
			}
		}
		if len(parts) > 0 {
			return parts
		}
	}
	return content
}
