package openai

import "github.com/songquanpeng/one-api/relay/model"

// ResponsesAPIRequest represents a lightweight parse of the OpenAI Responses API request body.
// Only fields needed for routing, token counting, and billing are extracted.
type ResponsesAPIRequest struct {
	Model           string   `json:"model"`
	Input           any      `json:"input,omitempty"`
	Instructions    string   `json:"instructions,omitempty"`
	Stream          bool     `json:"stream,omitempty"`
	MaxOutputTokens int      `json:"max_output_tokens,omitempty"`
	Temperature     *float64 `json:"temperature,omitempty"`
	TopP            *float64 `json:"top_p,omitempty"`
}

// ResponsesAPIResponse represents the OpenAI Responses API response.
type ResponsesAPIResponse struct {
	Id     string                `json:"id"`
	Object string                `json:"object"`
	Status string                `json:"status"`
	Output []ResponsesOutputItem `json:"output,omitempty"`
	Usage  ResponsesAPIUsage     `json:"usage,omitempty"`
	Error  model.Error           `json:"error,omitempty"`
}

// ResponsesAPIUsage represents the token usage in Responses API format.
type ResponsesAPIUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// ResponsesOutputItem represents an item in the output array.
type ResponsesOutputItem struct {
	Type    string                 `json:"type"`
	Role    string                 `json:"role,omitempty"`
	Content []ResponsesContentPart `json:"content,omitempty"`
}

// ResponsesContentPart represents a content part in an output item.
type ResponsesContentPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// ResponsesStreamEvent represents a parsed SSE event from the Responses API stream.
type ResponsesStreamEvent struct {
	Type     string                `json:"type"`
	Delta    string                `json:"delta,omitempty"`
	Response *ResponsesAPIResponse `json:"response,omitempty"`
}
