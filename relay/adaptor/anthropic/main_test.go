package anthropic

import "testing"

func TestStreamResponseClaude2OpenAIIncludesReasoningContent(t *testing.T) {
	streamResponse, meta := StreamResponseClaude2OpenAI(&StreamResponse{
		Type: "content_block_delta",
		Delta: &Delta{
			Type:     "thinking_delta",
			Thinking: "chain-of-thought-summary",
		},
	})

	if meta != nil {
		t.Fatalf("expected no response metadata for thinking delta, got %+v", meta)
	}
	if streamResponse == nil {
		t.Fatal("expected stream response")
	}
	if len(streamResponse.Choices) != 1 {
		t.Fatalf("expected exactly one choice, got %d", len(streamResponse.Choices))
	}
	if streamResponse.Choices[0].Delta.ReasoningContent != "chain-of-thought-summary" {
		t.Fatalf("expected reasoning content to be preserved, got %#v", streamResponse.Choices[0].Delta.ReasoningContent)
	}
}

func TestResponseClaude2OpenAIIncludesReasoningContent(t *testing.T) {
	response := ResponseClaude2OpenAI(&Response{
		Id:    "msg_123",
		Model: "claude-3-7-sonnet",
		Content: []Content{
			{Type: "thinking", Thinking: "reasoning summary"},
			{Type: "text", Text: "final answer"},
		},
	})

	if response == nil {
		t.Fatal("expected response")
	}
	if len(response.Choices) != 1 {
		t.Fatalf("expected exactly one choice, got %d", len(response.Choices))
	}
	message := response.Choices[0].Message
	if message.ReasoningContent != "reasoning summary" {
		t.Fatalf("expected reasoning content to be preserved, got %#v", message.ReasoningContent)
	}
	if message.Content != "final answer" {
		t.Fatalf("expected final text content to be preserved, got %#v", message.Content)
	}
}
