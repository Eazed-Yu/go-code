package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	agentapp "github.com/eazed/go-code/internal/application/agent"
	"github.com/eazed/go-code/internal/config"
	"github.com/eazed/go-code/internal/domain/chat"
)

type Client struct {
	cfg        config.DeepSeekConfig
	logger     *slog.Logger
	httpClient *http.Client
}

func NewClient(cfg config.DeepSeekConfig, logger *slog.Logger) *Client {
	if logger == nil {
		logger = slog.Default()
	}
	return &Client{
		cfg:    cfg,
		logger: logger,
		httpClient: &http.Client{
			Timeout: time.Duration(cfg.RequestTimeoutSec) * time.Second,
		},
	}
}

type chatCompletionRequest struct {
	Model       string         `json:"model"`
	Messages    []chat.Message `json:"messages"`
	Temperature float64        `json:"temperature,omitempty"`
	MaxTokens   int            `json:"max_tokens,omitempty"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chat.Message `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

type toolCompletionRequest struct {
	Model      string                  `json:"model"`
	Messages   []toolCompletionMessage `json:"messages"`
	Tools      []toolSpec              `json:"tools,omitempty"`
	ToolChoice string                  `json:"tool_choice,omitempty"`
}

type toolCompletionMessage struct {
	Role       string          `json:"role"`
	Content    string          `json:"content,omitempty"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolCalls  []toolCallEntry `json:"tool_calls,omitempty"`
}

type toolCallEntry struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function toolFunctionCall `json:"function"`
}

type toolFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type toolSpec struct {
	Type     string           `json:"type"`
	Function toolFunctionSpec `json:"function"`
}

type toolFunctionSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

type toolCompletionResponse struct {
	Choices []struct {
		Message toolCompletionMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

func (c *Client) Chat(ctx context.Context, req chat.Request, temperature float64, maxTokens int) (chat.Response, error) {
	messages := make([]chat.Message, 0, len(req.Messages)+1)
	if strings.TrimSpace(req.SystemPrompt) != "" {
		messages = append(messages, chat.Message{
			Role:    chat.RoleSystem,
			Content: req.SystemPrompt,
		})
	}
	messages = append(messages, req.Messages...)

	payload := chatCompletionRequest{
		Model:       c.cfg.Model,
		Messages:    messages,
		Temperature: temperature,
		MaxTokens:   maxTokens,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return chat.Response{}, fmt.Errorf("marshal request: %w", err)
	}

	url := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chat.Response{}, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return chat.Response{}, fmt.Errorf("send request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return chat.Response{}, fmt.Errorf("read response: %w", err)
	}

	var parsed chatCompletionResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return chat.Response{}, fmt.Errorf("unmarshal response: %w", err)
	}

	if httpResp.StatusCode >= 400 {
		if parsed.Error != nil {
			return chat.Response{}, fmt.Errorf("deepseek error [%s]: %s", parsed.Error.Code, parsed.Error.Message)
		}
		return chat.Response{}, fmt.Errorf("deepseek HTTP error: %s", httpResp.Status)
	}

	if len(parsed.Choices) == 0 {
		return chat.Response{}, fmt.Errorf("deepseek returned empty choices")
	}

	content := strings.TrimSpace(parsed.Choices[0].Message.Content)
	if content == "" {
		return chat.Response{}, fmt.Errorf("deepseek returned empty content")
	}

	return chat.Response{Content: content}, nil
}

func (c *Client) CreateCompletion(ctx context.Context, req agentapp.CompletionInput) (agentapp.CompletionOutput, error) {
	payload := toolCompletionRequest{
		Model:      req.Model,
		Messages:   mapMessages(req.Messages),
		Tools:      mapTools(req.Tools),
		ToolChoice: req.ToolChoice,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return agentapp.CompletionOutput{}, fmt.Errorf("marshal request: %w", err)
	}

	url := strings.TrimRight(c.cfg.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return agentapp.CompletionOutput{}, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return agentapp.CompletionOutput{}, fmt.Errorf("send request: %w", err)
	}
	defer httpResp.Body.Close()

	respBody, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return agentapp.CompletionOutput{}, fmt.Errorf("read response: %w", err)
	}

	var parsed toolCompletionResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return agentapp.CompletionOutput{}, fmt.Errorf("unmarshal response: %w", err)
	}

	if httpResp.StatusCode >= 400 {
		if parsed.Error != nil {
			return agentapp.CompletionOutput{}, fmt.Errorf("deepseek error [%s]: %s", parsed.Error.Code, parsed.Error.Message)
		}
		return agentapp.CompletionOutput{}, fmt.Errorf("deepseek HTTP error: %s", httpResp.Status)
	}
	if len(parsed.Choices) == 0 {
		return agentapp.CompletionOutput{}, fmt.Errorf("deepseek returned empty choices")
	}

	return agentapp.CompletionOutput{
		Message: mapMessageBack(parsed.Choices[0].Message),
	}, nil
}

func mapMessages(in []agentapp.DomainMessage) []toolCompletionMessage {
	out := make([]toolCompletionMessage, 0, len(in))
	for _, m := range in {
		entry := toolCompletionMessage{
			Role:       m.Role,
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		}
		if len(m.ToolCalls) > 0 {
			entry.ToolCalls = make([]toolCallEntry, 0, len(m.ToolCalls))
			for _, tc := range m.ToolCalls {
				entry.ToolCalls = append(entry.ToolCalls, toolCallEntry{
					ID:   tc.ID,
					Type: tc.Type,
					Function: toolFunctionCall{
						Name:      tc.Name,
						Arguments: tc.Arguments,
					},
				})
			}
		}
		out = append(out, entry)
	}
	return out
}

func mapTools(in []agentapp.ToolSpec) []toolSpec {
	out := make([]toolSpec, 0, len(in))
	for _, t := range in {
		out = append(out, toolSpec{
			Type: t.Type,
			Function: toolFunctionSpec{
				Name:        t.Name,
				Description: t.Description,
				Parameters:  t.Parameters,
			},
		})
	}
	return out
}

func mapMessageBack(in toolCompletionMessage) agentapp.DomainMessage {
	out := agentapp.DomainMessage{
		Role:    in.Role,
		Content: in.Content,
	}
	if len(in.ToolCalls) > 0 {
		out.ToolCalls = make([]agentapp.DomainToolCall, 0, len(in.ToolCalls))
		for _, tc := range in.ToolCalls {
			out.ToolCalls = append(out.ToolCalls, agentapp.DomainToolCall{
				ID:        tc.ID,
				Type:      tc.Type,
				Name:      tc.Function.Name,
				Arguments: tc.Function.Arguments,
			})
		}
	}
	return out
}
