package agent

import (
	"context"
	"strings"
	"testing"
)

type fakeLLMClient struct{}

func (f *fakeLLMClient) CreateCompletion(ctx context.Context, req CompletionInput) (CompletionOutput, error) {
	return CompletionOutput{}, nil
}

type fakeToolExecutor struct {
	lastSessionCwd string
	lastFilePath   string
	lastOldString  string
	lastNewString  string
	lastReplaceAll bool
	result         ToolExecutionResult
}

func (f *fakeToolExecutor) RunCommand(ctx context.Context, sessionCwd, command string, cwd string, timeoutSec int) (ToolExecutionResult, error) {
	return ToolExecutionResult{}, nil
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
