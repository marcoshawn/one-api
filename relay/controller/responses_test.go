package controller

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/songquanpeng/one-api/relay/adaptor/openai"
	"github.com/songquanpeng/one-api/relay/apitype"
	"github.com/songquanpeng/one-api/relay/meta"
	relaymodel "github.com/songquanpeng/one-api/relay/model"
)

var initResponsesTokenEncoders sync.Once

func ensureResponsesTokenEncoders() {
	initResponsesTokenEncoders.Do(openai.InitTokenEncoders)
}

func TestBuildMappedResponsesRequestBodyRewritesModelAndPreservesFields(t *testing.T) {
	rawRequest := []byte(`{"model":"gpt-4o","input":"hello","stream":true,"extra":{"nested":1}}`)

	body, err := buildMappedResponsesRequestBody(rawRequest, "gpt-4o-mini")
	if err != nil {
		t.Fatalf("buildMappedResponsesRequestBody returned error: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatalf("failed to unmarshal rewritten request: %v", err)
	}

	if parsed["model"] != "gpt-4o-mini" {
		t.Fatalf("expected rewritten model to be gpt-4o-mini, got %#v", parsed["model"])
	}
	if parsed["input"] != "hello" {
		t.Fatalf("expected input to be preserved, got %#v", parsed["input"])
	}
	extra, ok := parsed["extra"].(map[string]any)
	if !ok {
		t.Fatalf("expected extra field to be preserved as object, got %#v", parsed["extra"])
	}
	if extra["nested"] != float64(1) {
		t.Fatalf("expected nested field to be preserved, got %#v", extra["nested"])
	}
}

func TestCountPromptTokensFromResponsesRequestIncludesInstructionsAndInputTextParts(t *testing.T) {
	ensureResponsesTokenEncoders()

	request := openai.ResponsesAPIRequest{
		Model:        "gpt-4o",
		Instructions: "follow the system instructions",
		Input: []any{
			map[string]any{
				"role": "user",
				"content": []any{
					map[string]any{"type": "input_text", "text": "hello"},
					map[string]any{"type": "input_text", "text": "world"},
				},
			},
		},
	}

	expected := openai.CountTokenText(request.Instructions, request.Model) +
		openai.CountTokenMessages([]relaymodel.Message{
			{
				Role: "user",
				Content: []any{
					map[string]any{"type": "text", "text": "hello"},
					map[string]any{"type": "text", "text": "world"},
				},
			},
		}, request.Model)

	actual := countPromptTokensFromResponsesRequest(request)
	if actual != expected {
		t.Fatalf("expected %d prompt tokens, got %d", expected, actual)
	}
}

func TestValidateResponsesAPITypeRejectsUnsupportedChannels(t *testing.T) {
	if err := validateResponsesAPIType(apitype.OpenAI); err != nil {
		t.Fatalf("expected OpenAI api type to be accepted, got error: %v", err)
	}

	err := validateResponsesAPIType(apitype.Anthropic)
	if err == nil {
		t.Fatal("expected Anthropc api type to be rejected")
	}
	if !strings.Contains(err.Error(), "responses API") {
		t.Fatalf("expected compatibility error message, got %q", err.Error())
	}
}

func TestResponsesStreamHandlerHandlesLargeCompletedEvent(t *testing.T) {
	ensureResponsesTokenEncoders()
	gin.SetMode(gin.TestMode)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)

	metaObj := &meta.Meta{
		ActualModelName: "gpt-4o",
		PromptTokens:    7,
		IsStream:        true,
	}

	largeText := strings.Repeat("x", 70*1024)
	streamBody := strings.Join([]string{
		"data: {\"type\":\"response.output_text.delta\",\"delta\":\"hi\"}",
		"data: {\"type\":\"response.completed\",\"response\":{\"usage\":{\"input_tokens\":11,\"output_tokens\":13,\"total_tokens\":24},\"output\":[{\"content\":[{\"type\":\"output_text\",\"text\":\"" + largeText + "\"}]}]}}",
		"data: [DONE]",
		"",
	}, "\n")

	resp := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(streamBody)),
		Header:     make(http.Header),
	}

	usage, errWithStatus := openai.ResponsesStreamHandler(ctx, resp, metaObj)
	if errWithStatus != nil {
		t.Fatalf("expected no stream handler error, got %+v", errWithStatus)
	}
	if usage == nil {
		t.Fatal("expected usage to be extracted")
	}
	if usage.PromptTokens != 11 || usage.CompletionTokens != 13 || usage.TotalTokens != 24 {
		t.Fatalf("expected upstream usage to be preserved, got %+v", usage)
	}
	if !strings.Contains(recorder.Body.String(), "response.completed") {
		t.Fatal("expected completed event to be forwarded to client")
	}
}
