package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	defaultMaxToolRounds = 50
)

type LLMClient interface {
	CreateCompletion(ctx context.Context, req CompletionInput, output CompletionStreamHandler) (CompletionOutput, error)
}

type ToolExecutor interface {
	RunCommand(ctx context.Context, sessionCwd, command string, cwd string, timeoutSec int, output ToolOutputHandler) (ToolExecutionResult, error)
	SetWorkingDirectory(sessionCwd, target string) (string, error)
	EditFile(ctx context.Context, sessionCwd, filePath, oldString, newString string, replaceAll bool) (ToolExecutionResult, error)
}

type CompletionInput struct {
	Model      string
	Messages   []DomainMessage
	Tools      []ToolSpec
	ToolChoice string
}

type CompletionOutput struct {
	Message DomainMessage
}

type DomainMessage struct {
	Role       string
	Content    string
	ToolCallID string
	ToolCalls  []DomainToolCall
}

type DomainToolCall struct {
	ID        string
	Type      string
	Name      string
	Arguments string
}

type ToolSpec struct {
	Type        string
	Name        string
	Description string
	Parameters  json.RawMessage
}

type ToolExecutionResult struct {
	OK       bool
	Cwd      string
	ExitCode *int
	Stdout   string
	Stderr   string
	TimedOut bool
	Message  string
}

type Service struct {
	client        LLMClient
	tools         ToolExecutor
	model         string
	maxToolRounds int
	defaultCwd    string
}

func NewService(client LLMClient, tools ToolExecutor, model string, maxToolRounds int) (*Service, error) {
	if strings.TrimSpace(model) == "" {
		return nil, errors.New("model is required")
	}
	if maxToolRounds <= 0 {
		maxToolRounds = defaultMaxToolRounds
	}
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("resolve cwd: %w", err)
	}
	return &Service{
		client:        client,
		tools:         tools,
		model:         model,
		maxToolRounds: maxToolRounds,
		defaultCwd:    cwd,
	}, nil
}

type Session struct {
	Cwd     string
	History []DomainMessage
}

func (s *Service) NewSession(systemPrompt string) Session {
	history := []DomainMessage{
		{
			Role:    "system",
			Content: systemPrompt,
		},
	}
	return Session{
		Cwd:     s.defaultCwd,
		History: history,
	}
}

func (s *Service) RunPrompt(ctx context.Context, session *Session, prompt string, hook Hook) (string, error) {
	session.History = append(session.History, DomainMessage{
		Role:    "user",
		Content: prompt,
	})

	for round := 0; round < s.maxToolRounds; round++ {
		startedAt := time.Now()
		if hook != nil {
			hook.OnAssistantStart(AssistantStartEvent{StartedAt: startedAt})
		}
		resp, err := s.client.CreateCompletion(ctx, CompletionInput{
			Model:      s.model,
			Messages:   session.History,
			Tools:      BuiltinTools(),
			ToolChoice: "auto",
		}, CompletionStreamHandlers{
			AssistantDelta: func(event AssistantDeltaEvent) {
				if hook == nil {
					return
				}
				if event.Timestamp.IsZero() {
					event.Timestamp = time.Now()
				}
				hook.OnAssistantDelta(event)
			},
			ToolCallDelta: func(event ToolCallDeltaEvent) {
				if hook == nil {
					return
				}
				if event.Timestamp.IsZero() {
					event.Timestamp = time.Now()
				}
				hook.OnToolCallDelta(event)
			},
		})
		if err != nil {
			return "", err
		}
		if hook != nil {
			finishedAt := time.Now()
			hook.OnAssistantFinish(AssistantFinishEvent{
				StartedAt:  startedAt,
				FinishedAt: finishedAt,
				Duration:   finishedAt.Sub(startedAt),
				Message:    resp.Message,
			})
		}

		session.History = append(session.History, resp.Message)
		if len(resp.Message.ToolCalls) == 0 {
			return strings.TrimSpace(resp.Message.Content), nil
		}

		for _, tc := range resp.Message.ToolCalls {
			result := s.executeToolCall(ctx, session, tc, hook)
			raw, _ := json.MarshalIndent(result, "", "  ")
			session.History = append(session.History, DomainMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				Content:    string(raw),
			})
		}
	}

	return "", fmt.Errorf("exceeded max tool rounds: %d", s.maxToolRounds)
}

func (s *Service) executeToolCall(ctx context.Context, session *Session, call DomainToolCall, hook Hook) ToolExecutionResult {
	args, err := parseArguments(call.Arguments)
	if err != nil {
		return ToolExecutionResult{
			OK:      false,
			Cwd:     session.Cwd,
			Message: err.Error(),
		}
	}

	switch call.Name {
	case "run_command":
		command, _ := args["command"].(string)
		cwd, _ := args["cwd"].(string)
		timeoutSec := toInt(args["timeout_ms"]) / 1000
		if timeoutSec <= 0 {
			timeoutSec = 120
		}
		if strings.TrimSpace(command) == "" {
			return ToolExecutionResult{
				OK:      false,
				Cwd:     session.Cwd,
				Message: "missing command",
			}
		}
		summary := fmt.Sprintf("cwd=%s command=%s", resolvedPath(session.Cwd, cwd), command)
		return s.runTool(ctx, call, hook, "命令执行", summary, session.Cwd, func(output ToolOutputHandler) (ToolExecutionResult, error) {
			return s.tools.RunCommand(ctx, session.Cwd, command, cwd, timeoutSec, output)
		})
	case "set_working_directory":
		target, _ := args["path"].(string)
		if strings.TrimSpace(target) == "" {
			return ToolExecutionResult{
				OK:      false,
				Cwd:     session.Cwd,
				Message: "missing path",
			}
		}
		summary := fmt.Sprintf("target=%s", resolvedPath(session.Cwd, target))
		result := s.runTool(ctx, call, hook, "目录切换", summary, session.Cwd, func(output ToolOutputHandler) (ToolExecutionResult, error) {
			next, setErr := s.tools.SetWorkingDirectory(session.Cwd, target)
			if setErr != nil {
				return ToolExecutionResult{}, setErr
			}
			session.Cwd = next
			if output != nil {
				output(ToolOutputEvent{
					CallID:     call.ID,
					Name:       call.Name,
					StreamName: "system",
					Content:    "工作目录已切换到 " + session.Cwd,
					Timestamp:  time.Now(),
				})
			}
			return ToolExecutionResult{
				OK:      true,
				Cwd:     session.Cwd,
				Message: "working directory updated",
			}, nil
		})
		return result
	case "edit_file":
		filePath, _ := args["file_path"].(string)
		oldString, _ := args["old_string"].(string)
		newString, _ := args["new_string"].(string)
		replaceAll, _ := args["replace_all"].(bool)
		if strings.TrimSpace(filePath) == "" {
			return ToolExecutionResult{
				OK:      false,
				Cwd:     session.Cwd,
				Message: "missing file_path",
			}
		}
		summary := fmt.Sprintf("file=%s replace_all=%t", resolvedPath(session.Cwd, filePath), replaceAll)
		return s.runTool(ctx, call, hook, "文件编辑", summary, session.Cwd, func(output ToolOutputHandler) (ToolExecutionResult, error) {
			if output != nil {
				output(ToolOutputEvent{
					CallID:     call.ID,
					Name:       call.Name,
					StreamName: "system",
					Content:    "准备编辑文件 " + resolvedPath(session.Cwd, filePath),
					Timestamp:  time.Now(),
				})
			}
			return s.tools.EditFile(ctx, session.Cwd, filePath, oldString, newString, replaceAll)
		})
	default:
		return ToolExecutionResult{
			OK:      false,
			Cwd:     session.Cwd,
			Message: "unknown tool: " + call.Name,
		}
	}
}

func (s *Service) runTool(ctx context.Context, call DomainToolCall, hook Hook, title, summary, cwd string, run func(ToolOutputHandler) (ToolExecutionResult, error)) ToolExecutionResult {
	startedAt := time.Now()
	if hook != nil {
		hook.OnToolStart(ToolStartEvent{
			CallID:    call.ID,
			Name:      call.Name,
			Title:     title,
			Summary:   summary,
			Cwd:       cwd,
			StartedAt: startedAt,
		})
	}

	output := func(event ToolOutputEvent) {
		if hook == nil {
			return
		}
		if event.CallID == "" {
			event.CallID = call.ID
		}
		if event.Name == "" {
			event.Name = call.Name
		}
		if event.Timestamp.IsZero() {
			event.Timestamp = time.Now()
		}
		hook.OnToolOutput(event)
	}

	result, execErr := run(output)
	if execErr != nil {
		result = ToolExecutionResult{
			OK:      false,
			Cwd:     cwd,
			Message: execErr.Error(),
		}
	}

	if hook != nil {
		finishedAt := time.Now()
		hook.OnToolFinish(ToolFinishEvent{
			CallID:     call.ID,
			Name:       call.Name,
			Title:      title,
			Summary:    summary,
			Cwd:        cwd,
			StartedAt:  startedAt,
			FinishedAt: finishedAt,
			Duration:   finishedAt.Sub(startedAt),
			Result:     result,
		})
	}
	return result
}

func parseArguments(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, nil
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, fmt.Errorf("invalid tool arguments json: %w", err)
	}
	return parsed, nil
}

func toInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	default:
		return 0
	}
}

func resolvedPath(base, p string) string {
	if strings.TrimSpace(p) == "" {
		return base
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(base, p))
}

func BuiltinTools() []ToolSpec {
	return []ToolSpec{
		{
			Type:        "function",
			Name:        "run_command",
			Description: "execute terminal command",
			Parameters: json.RawMessage(`{
  "type": "object",
  "properties": {
    "command": {"type":"string","description":"shell command"},
    "cwd": {"type":"string","description":"optional cwd path"},
    "timeout_ms": {"type":"number","description":"timeout in milliseconds"}
  },
  "required": ["command"],
  "additionalProperties": false
}`),
		},
		{
			Type:        "function",
			Name:        "set_working_directory",
			Description: "set default cwd for next commands",
			Parameters: json.RawMessage(`{
  "type": "object",
  "properties": {
    "path": {"type":"string","description":"target directory path"}
  },
  "required": ["path"],
  "additionalProperties": false
}`),
		},
		{
			Type:        "function",
			Name:        "edit_file",
			Description: "edit a text file in place or create it when old_string is empty and the file does not exist",
			Parameters: json.RawMessage(`{
  "type": "object",
  "properties": {
    "file_path": {"type":"string","description":"target file path, absolute or relative to current working directory"},
    "old_string": {"type":"string","description":"existing text to replace; use empty string only when creating a new file"},
    "new_string": {"type":"string","description":"replacement text"},
    "replace_all": {"type":"boolean","description":"replace all matches when true; otherwise exactly one match must exist"}
  },
  "required": ["file_path", "old_string", "new_string"],
  "additionalProperties": false
}`),
		},
	}
}
