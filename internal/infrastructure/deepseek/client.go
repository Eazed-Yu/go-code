package deepseek

import (
	"bufio"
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
	Stream     bool                    `json:"stream,omitempty"`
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

type toolCompletionChunk struct {
	Choices []struct {
		Delta struct {
			Role      string               `json:"role,omitempty"`
			Content   string               `json:"content,omitempty"`
			ToolCalls []toolCallChunkEntry `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    string `json:"code"`
	} `json:"error,omitempty"`
}

type toolCallChunkEntry struct {
	Index    int    `json:"index"`
	ID       string `json:"id,omitempty"`
	Type     string `json:"type,omitempty"`
	Function struct {
		Name      string `json:"name,omitempty"`
		Arguments string `json:"arguments,omitempty"`
	} `json:"function,omitempty"`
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

func (c *Client) CreateCompletion(ctx context.Context, req agentapp.CompletionInput, output agentapp.CompletionStreamHandler) (agentapp.CompletionOutput, error) {
	payload := toolCompletionRequest{
		Model:      req.Model,
		Messages:   mapMessages(req.Messages),
		Tools:      mapTools(req.Tools),
		ToolChoice: req.ToolChoice,
		Stream:     true,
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

	if httpResp.StatusCode >= 400 {
		respBody, readErr := io.ReadAll(httpResp.Body)
		if readErr != nil {
			return agentapp.CompletionOutput{}, fmt.Errorf("read response: %w", readErr)
		}
		var parsed toolCompletionResponse
		if err := json.Unmarshal(respBody, &parsed); err != nil {
			return agentapp.CompletionOutput{}, fmt.Errorf("unmarshal response: %w", err)
		}
		if parsed.Error != nil {
			return agentapp.CompletionOutput{}, fmt.Errorf("deepseek error [%s]: %s", parsed.Error.Code, parsed.Error.Message)
		}
		return agentapp.CompletionOutput{}, fmt.Errorf("deepseek HTTP error: %s", httpResp.Status)
	}
	return readStreamingCompletion(httpResp.Body, req.Tools, output)
}

func readStreamingCompletion(body io.Reader, tools []agentapp.ToolSpec, output agentapp.CompletionStreamHandler) (agentapp.CompletionOutput, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	message := agentapp.DomainMessage{Role: "assistant"}
	toolCalls := make(map[int]*agentapp.DomainToolCall)
	order := make([]int, 0, 4)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		if !strings.HasPrefix(line, "data:") {
			continue
		}

		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}

		var chunk toolCompletionChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			return agentapp.CompletionOutput{}, fmt.Errorf("unmarshal stream chunk: %w", err)
		}
		if chunk.Error != nil {
			return agentapp.CompletionOutput{}, fmt.Errorf("deepseek error [%s]: %s", chunk.Error.Code, chunk.Error.Message)
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Role != "" {
				message.Role = choice.Delta.Role
			}
			if choice.Delta.Content != "" {
				message.Content += choice.Delta.Content
				if output != nil {
					output.OnAssistantDelta(agentapp.AssistantDeltaEvent{
						Content:   choice.Delta.Content,
						Timestamp: time.Now(),
					})
				}
			}
			for _, tc := range choice.Delta.ToolCalls {
				call, ok := toolCalls[tc.Index]
				if !ok {
					call = &agentapp.DomainToolCall{}
					toolCalls[tc.Index] = call
					order = append(order, tc.Index)
				}
				if tc.ID != "" {
					call.ID = tc.ID
				}
				if tc.Type != "" {
					call.Type = tc.Type
				}
				if tc.Function.Name != "" {
					call.Name += tc.Function.Name
				}
				if tc.Function.Arguments != "" {
					call.Arguments += tc.Function.Arguments
				}
				if output != nil {
					resolvedName, tentative := resolveToolNameCandidate(call.Name, tools)
					output.OnToolCallDelta(agentapp.ToolCallDeltaEvent{
						Index:            tc.Index,
						CallID:           call.ID,
						RawName:          call.Name,
						ResolvedName:     resolvedName,
						ArgumentsPreview: previewArguments(call.Arguments),
						IsTentative:      tentative,
						Timestamp:        time.Now(),
					})
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return agentapp.CompletionOutput{}, fmt.Errorf("read stream: %w", err)
	}

	if len(order) > 0 {
		message.ToolCalls = make([]agentapp.DomainToolCall, 0, len(order))
		for _, idx := range order {
			message.ToolCalls = append(message.ToolCalls, *toolCalls[idx])
		}
	}
	if strings.TrimSpace(message.Content) == "" && len(message.ToolCalls) == 0 {
		return agentapp.CompletionOutput{}, fmt.Errorf("deepseek returned empty choices")
	}
	return agentapp.CompletionOutput{Message: message}, nil
}

func resolveToolNameCandidate(raw string, tools []agentapp.ToolSpec) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	var matched string
	count := 0
	for _, tool := range tools {
		if strings.HasPrefix(tool.Name, raw) {
			matched = tool.Name
			count++
		}
		if tool.Name == raw {
			return tool.Name, false
		}
	}
	if count == 1 {
		return matched, true
	}
	return raw, true
}

func previewArguments(v string) string {
	v = strings.Join(strings.Fields(strings.ReplaceAll(strings.ReplaceAll(v, "\r", " "), "\n", " ")), " ")
	const limit = 80
	runes := []rune(v)
	if len(runes) <= limit {
		return v
	}
	return string(runes[:limit-1]) + "…"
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
