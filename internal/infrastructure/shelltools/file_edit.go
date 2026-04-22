package shelltools

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	agentapp "github.com/eazed/go-code/internal/application/agent"
)

const maxEditableFileSize = 1 << 20

func (e *Executor) EditFile(_ context.Context, sessionCwd, filePath, oldString, newString string, replaceAll bool) (agentapp.ToolExecutionResult, error) {
	resolved := resolveCwd(sessionCwd, filePath)

	if err := ensureEditableFileSize(resolved); err != nil {
		return agentapp.ToolExecutionResult{
			OK:      false,
			Cwd:     sessionCwd,
			Message: err.Error(),
		}, nil
	}

	lineEnding, content, exists, readErr := readNormalizedFile(resolved)
	if readErr != nil {
		return agentapp.ToolExecutionResult{
			OK:      false,
			Cwd:     sessionCwd,
			Message: readErr.Error(),
		}, nil
	}

	if !exists {
		if oldString != "" {
			return agentapp.ToolExecutionResult{
				OK:      false,
				Cwd:     sessionCwd,
				Message: "file does not exist; set old_string to empty string to create it",
			}, nil
		}
		if err := os.MkdirAll(filepath.Dir(resolved), 0o755); err != nil {
			return agentapp.ToolExecutionResult{
				OK:      false,
				Cwd:     sessionCwd,
				Message: fmt.Sprintf("create parent directory: %v", err),
			}, nil
		}
		if err := os.WriteFile(resolved, []byte(newString), 0o644); err != nil {
			return agentapp.ToolExecutionResult{
				OK:      false,
				Cwd:     sessionCwd,
				Message: fmt.Sprintf("write file: %v", err),
			}, nil
		}
		return agentapp.ToolExecutionResult{
			OK:      true,
			Cwd:     sessionCwd,
			Message: "file created successfully",
			Stdout:  resolved,
		}, nil
	}

	if oldString == "" {
		if strings.TrimSpace(content) != "" {
			return agentapp.ToolExecutionResult{
				OK:      false,
				Cwd:     sessionCwd,
				Message: "cannot use empty old_string for a non-empty existing file",
			}, nil
		}
		if err := os.WriteFile(resolved, []byte(newString), 0o644); err != nil {
			return agentapp.ToolExecutionResult{
				OK:      false,
				Cwd:     sessionCwd,
				Message: fmt.Sprintf("write file: %v", err),
			}, nil
		}
		return agentapp.ToolExecutionResult{
			OK:      true,
			Cwd:     sessionCwd,
			Message: "empty file updated successfully",
			Stdout:  resolved,
		}, nil
	}

	matches := strings.Count(content, oldString)
	if matches == 0 {
		return agentapp.ToolExecutionResult{
			OK:      false,
			Cwd:     sessionCwd,
			Message: "string to replace not found in file",
		}, nil
	}
	if matches > 1 && !replaceAll {
		return agentapp.ToolExecutionResult{
			OK:      false,
			Cwd:     sessionCwd,
			Message: fmt.Sprintf("found %d matches; set replace_all=true or provide more specific old_string", matches),
		}, nil
	}

	updated := content
	if replaceAll {
		updated = strings.ReplaceAll(content, oldString, newString)
	} else {
		updated = strings.Replace(content, oldString, newString, 1)
	}

	if lineEnding == "\r\n" {
		updated = strings.ReplaceAll(updated, "\n", "\r\n")
	}

	if err := os.WriteFile(resolved, []byte(updated), 0o644); err != nil {
		return agentapp.ToolExecutionResult{
			OK:      false,
			Cwd:     sessionCwd,
			Message: fmt.Sprintf("write file: %v", err),
		}, nil
	}

	status := "file updated successfully"
	if replaceAll {
		status = fmt.Sprintf("file updated successfully; replaced %d occurrences", matches)
	}
	return agentapp.ToolExecutionResult{
		OK:      true,
		Cwd:     sessionCwd,
		Message: status,
		Stdout:  resolved,
	}, nil
}

func ensureEditableFileSize(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat file: %w", err)
	}
	if info.Size() > maxEditableFileSize {
		return fmt.Errorf("file is too large to edit: %d bytes", info.Size())
	}
	return nil
}

func readNormalizedFile(path string) (string, string, bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "\n", "", false, nil
		}
		return "\n", "", false, fmt.Errorf("read file: %w", err)
	}
	lineEnding := "\n"
	if strings.Contains(string(data), "\r\n") {
		lineEnding = "\r\n"
	}
	return lineEnding, strings.ReplaceAll(string(data), "\r\n", "\n"), true, nil
}
