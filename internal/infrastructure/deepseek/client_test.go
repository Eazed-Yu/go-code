package deepseek

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	agentapp "github.com/eazed/go-code/internal/application/agent"
	"github.com/eazed/go-code/internal/config"
)

func TestCreateCompletionStreamContent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"content\":\"你好\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"，世界\"}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewClient(config.DeepSeekConfig{
		BaseURL:           server.URL,
		APIKey:            "test",
		Model:             "deepseek-chat",
		RequestTimeoutSec: 30,
	}, slog.Default())

	var streamed strings.Builder
	resp, err := client.CreateCompletion(context.Background(), agentapp.CompletionInput{
		Model:      "deepseek-chat",
		Messages:   []agentapp.DomainMessage{{Role: "user", Content: "hi"}},
		ToolChoice: "auto",
	}, agentapp.CompletionStreamHandlers{
		AssistantDelta: func(event agentapp.AssistantDeltaEvent) {
			streamed.WriteString(event.Content)
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if streamed.String() != "你好，世界" {
		t.Fatalf("unexpected stream content: %q", streamed.String())
	}
	if resp.Message.Content != "你好，世界" {
		t.Fatalf("unexpected final content: %q", resp.Message.Content)
	}
}

func TestCreateCompletionStreamToolCalls(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"role\":\"assistant\",\"tool_calls\":[{\"index\":0,\"id\":\"call_1\",\"type\":\"function\",\"function\":{\"name\":\"run_command\",\"arguments\":\"{\\\"command\\\":\"}}]}}]}\n\n")
		_, _ = io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"function\":{\"arguments\":\"\\\"pwd\\\"}\"}}]}}]}\n\n")
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	client := NewClient(config.DeepSeekConfig{
		BaseURL:           server.URL,
		APIKey:            "test",
		Model:             "deepseek-chat",
		RequestTimeoutSec: 30,
	}, slog.Default())

	var tentativeName string
	resp, err := client.CreateCompletion(context.Background(), agentapp.CompletionInput{
		Model:    "deepseek-chat",
		Messages: []agentapp.DomainMessage{{Role: "user", Content: "hi"}},
		Tools: []agentapp.ToolSpec{
			{Name: "run_command"},
			{Name: "edit_file"},
		},
		ToolChoice: "auto",
	}, agentapp.CompletionStreamHandlers{
		ToolCallDelta: func(event agentapp.ToolCallDeltaEvent) {
			tentativeName = event.ResolvedName
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if tentativeName != "run_command" {
		t.Fatalf("unexpected tentative tool name: %q", tentativeName)
	}
	if len(resp.Message.ToolCalls) != 1 {
		t.Fatalf("expected 1 tool call, got %d", len(resp.Message.ToolCalls))
	}
	call := resp.Message.ToolCalls[0]
	if call.ID != "call_1" || call.Name != "run_command" || call.Arguments != "{\"command\":\"pwd\"}" {
		t.Fatalf("unexpected tool call: %+v", call)
	}
}
