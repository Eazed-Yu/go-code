package assistant

import (
	"context"
	"errors"
	"testing"

	"github.com/eazed/go-code/internal/config"
	"github.com/eazed/go-code/internal/domain/chat"
)

type fakeClient struct {
	lastReq       chat.Request
	lastTemp      float64
	lastMaxTokens int
	resp          chat.Response
	err           error
}

func (f *fakeClient) Chat(ctx context.Context, req chat.Request, temperature float64, maxTokens int) (chat.Response, error) {
	f.lastReq = req
	f.lastTemp = temperature
	f.lastMaxTokens = maxTokens
	if f.err != nil {
		return chat.Response{}, f.err
	}
	return f.resp, nil
}

func TestServiceChat(t *testing.T) {
	client := &fakeClient{
		resp: chat.Response{Content: "ok"},
	}
	svc := NewService(client, config.AssistantConfig{
		SystemPrompt: "default-system",
		MaxHistory:   2,
		Temperature:  0.3,
		MaxTokens:    123,
	})

	req := chat.Request{
		Messages: []chat.Message{
			{Role: chat.RoleUser, Content: "1"},
			{Role: chat.RoleAssistant, Content: "2"},
			{Role: chat.RoleUser, Content: "3"},
		},
	}

	resp, err := svc.Chat(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "ok" {
		t.Fatalf("unexpected content: %s", resp.Content)
	}

	if client.lastReq.SystemPrompt != "default-system" {
		t.Fatalf("system prompt not applied")
	}
	if got := len(client.lastReq.Messages); got != 2 {
		t.Fatalf("history not trimmed, got %d", got)
	}
	if client.lastTemp != 0.3 || client.lastMaxTokens != 123 {
		t.Fatalf("model options not forwarded")
	}
}

func TestServiceChatClientError(t *testing.T) {
	client := &fakeClient{err: errors.New("network")}
	svc := NewService(client, config.AssistantConfig{SystemPrompt: "x", MaxHistory: 3})

	_, err := svc.Chat(context.Background(), chat.Request{
		Messages: []chat.Message{{Role: chat.RoleUser, Content: "hello"}},
	})
	if err == nil {
		t.Fatalf("expected error")
	}
}
