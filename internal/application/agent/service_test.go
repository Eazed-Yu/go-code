package agent

import (
	"context"
	"strings"
	"testing"
)

type fakeLLMClient struct{}

func (f *fakeLLMClient) CreateCompletion(ctx context.Context, req CompletionInput, output CompletionStreamHandler) (CompletionOutput, error) {
	if output != nil {
		output.OnAssistantDelta(AssistantDeltaEvent{Content: "partial"})
		output.OnToolCallDelta(ToolCallDeltaEvent{
			Index:        0,
			RawName:      "run_",
			ResolvedName: "run_command",
			IsTentative:  true,
		})
	}
	return CompletionOutput{}, nil
}

type fakeToolExecutor struct {
	lastSessionCwd string
	lastFilePath   string
	lastOldString  string
	lastNewString  string
	lastReplaceAll bool
	runCommandHits int
	result         ToolExecutionResult
}

func (f *fakeToolExecutor) RunCommand(ctx context.Context, sessionCwd, command string, cwd string, timeoutSec int, output ToolOutputHandler) (ToolExecutionResult, error) {
	f.runCommandHits++
	if output != nil {
		output(ToolOutputEvent{
			StreamName: "stdout",
			Content:    "hello\n",
		})
	}
	return f.result, nil
}

func (f *fakeToolExecutor) SetWorkingDirectory(sessionCwd, target string) (string, error) {
	return target, nil
}

func (f *fakeToolExecutor) EditFile(ctx context.Context, sessionCwd, filePath, oldString, newString string, replaceAll bool) (ToolExecutionResult, error) {
	f.lastSessionCwd = sessionCwd
	f.lastFilePath = filePath
	f.lastOldString = oldString
	f.lastNewString = newString
	f.lastReplaceAll = replaceAll
	return f.result, nil
}

func TestBuiltinToolsIncludesEditFile(t *testing.T) {
	tools := BuiltinTools()
	for _, tool := range tools {
		if tool.Name == "edit_file" {
			return
		}
	}
	t.Fatalf("edit_file tool not found")
}

func TestExecuteToolCallEditFile(t *testing.T) {
	exec := &fakeToolExecutor{
		result: ToolExecutionResult{
			OK:      true,
			Cwd:     "/tmp/project",
			Message: "file updated successfully",
		},
	}
	svc := &Service{
		client:        &fakeLLMClient{},
		tools:         exec,
		model:         "test-model",
		maxToolRounds: 1,
		defaultCwd:    "/tmp/project",
	}
	session := &Session{Cwd: "/tmp/project"}

	result := svc.executeToolCall(context.Background(), session, DomainToolCall{
		ID:        "call-1",
		Name:      "edit_file",
		Arguments: `{"file_path":"main.go","old_string":"old","new_string":"new","replace_all":true}`,
	}, nil)

	if !result.OK {
		t.Fatalf("expected success, got %+v", result)
	}
	if exec.lastFilePath != "main.go" || exec.lastOldString != "old" || exec.lastNewString != "new" || !exec.lastReplaceAll {
		t.Fatalf("unexpected executor args: %+v", exec)
	}
}

func TestExecuteToolCallEditFileRequiresPath(t *testing.T) {
	svc := &Service{
		client:        &fakeLLMClient{},
		tools:         &fakeToolExecutor{},
		model:         "test-model",
		maxToolRounds: 1,
		defaultCwd:    "/tmp/project",
	}
	session := &Session{Cwd: "/tmp/project"}

	result := svc.executeToolCall(context.Background(), session, DomainToolCall{
		ID:        "call-1",
		Name:      "edit_file",
		Arguments: `{"old_string":"old","new_string":"new"}`,
	}, nil)

	if result.OK {
		t.Fatalf("expected failure, got %+v", result)
	}
	if !strings.Contains(result.Message, "missing file_path") {
		t.Fatalf("unexpected message: %s", result.Message)
	}
}

func TestExecuteToolCallRunCommandTriggersHooks(t *testing.T) {
	exec := &fakeToolExecutor{
		result: ToolExecutionResult{
			OK:      true,
			Cwd:     "/tmp/project",
			Message: "done",
		},
	}
	svc := &Service{
		client:        &fakeLLMClient{},
		tools:         exec,
		model:         "test-model",
		maxToolRounds: 1,
		defaultCwd:    "/tmp/project",
	}
	session := &Session{Cwd: "/tmp/project"}

	var started bool
	var streamed bool
	var finished bool
	result := svc.executeToolCall(context.Background(), session, DomainToolCall{
		ID:        "call-2",
		Name:      "run_command",
		Arguments: `{"command":"echo hi","cwd":".","timeout_ms":1000}`,
	}, HookFuncs{
		ToolStart: func(event ToolStartEvent) {
			started = true
			if event.Title == "" || event.Summary == "" {
				t.Fatalf("unexpected start event: %+v", event)
			}
		},
		ToolOutput: func(event ToolOutputEvent) {
			if strings.Contains(event.Content, "hello") {
				streamed = true
			}
		},
		ToolFinish: func(event ToolFinishEvent) {
			finished = true
			if !event.Result.OK {
				t.Fatalf("expected ok result in finish event")
			}
		},
	})

	if !result.OK {
		t.Fatalf("expected success, got %+v", result)
	}
	if exec.runCommandHits != 1 {
		t.Fatalf("expected run command to be invoked once")
	}
	if !started || !streamed || !finished {
		t.Fatalf("hook sequence incomplete: started=%t streamed=%t finished=%t", started, streamed, finished)
	}
}

func TestRunPromptTriggersAssistantHooks(t *testing.T) {
	client := &fakeLLMClient{}
	svc := &Service{
		client:        client,
		tools:         &fakeToolExecutor{},
		model:         "test-model",
		maxToolRounds: 1,
		defaultCwd:    "/tmp/project",
	}
	session := svc.NewSession("system")

	var started bool
	var delta bool
	var toolIntent bool
	var finished bool
	_, err := svc.RunPrompt(context.Background(), &session, "hello", HookFuncs{
		AssistantStart: func(event AssistantStartEvent) {
			started = true
		},
		AssistantDelta: func(event AssistantDeltaEvent) {
			if strings.Contains(event.Content, "partial") {
				delta = true
			}
		},
		ToolCallDelta: func(event ToolCallDeltaEvent) {
			if event.ResolvedName == "run_command" && event.IsTentative {
				toolIntent = true
			}
		},
		AssistantFinish: func(event AssistantFinishEvent) {
			finished = true
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !started || !delta || !toolIntent || !finished {
		t.Fatalf("assistant hook sequence incomplete: started=%t delta=%t toolIntent=%t finished=%t", started, delta, toolIntent, finished)
	}
}
