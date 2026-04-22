package shelltools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	agentapp "github.com/eazed/go-code/internal/application/agent"
)

const defaultMaxOutputChars = 12000

type Executor struct {
	maxOutputChars int
}

func NewExecutor(maxOutputChars int) *Executor {
	if maxOutputChars <= 0 {
		maxOutputChars = defaultMaxOutputChars
	}
	return &Executor{maxOutputChars: maxOutputChars}
}

func (e *Executor) RunCommand(ctx context.Context, sessionCwd, command string, cwd string, timeoutSec int) (agentapp.ToolExecutionResult, error) {
	resolved := resolveCwd(sessionCwd, cwd)
	if timeoutSec <= 0 {
		timeoutSec = 120
	}

	timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSec)*time.Second)
	defer cancel()

	shell, args := shellSpec(command)
	cmd := exec.CommandContext(timeoutCtx, shell, args...)
	cmd.Dir = resolved
	cmd.Env = os.Environ()

	var stdoutBuf bytes.Buffer
	var stderrBuf bytes.Buffer
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf

	err := cmd.Run()
	stdout := truncateOutput(stdoutBuf.String(), e.maxOutputChars)
	stderr := truncateOutput(stderrBuf.String(), e.maxOutputChars)

	timedOut := errors.Is(timeoutCtx.Err(), context.DeadlineExceeded)
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}

	ok := err == nil && !timedOut && exitCode == 0
	result := agentapp.ToolExecutionResult{
		OK:       ok,
		Cwd:      resolved,
		ExitCode: &exitCode,
		Stdout:   stdout,
		Stderr:   stderr,
		TimedOut: timedOut,
	}

	if err != nil && !timedOut {
		result.Message = err.Error()
	}

	return result, nil
}

func (e *Executor) SetWorkingDirectory(sessionCwd, target string) (string, error) {
	if strings.TrimSpace(target) == "" {
		return "", errors.New("path is required")
	}
	resolved := resolveCwd(sessionCwd, target)
	stat, err := os.Stat(resolved)
	if err != nil {
		return "", fmt.Errorf("directory not accessible: %w", err)
	}
	if !stat.IsDir() {
		return "", fmt.Errorf("not a directory: %s", resolved)
	}
	return resolved, nil
}

func resolveCwd(sessionCwd, target string) string {
	if strings.TrimSpace(target) == "" {
		return sessionCwd
	}
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	return filepath.Clean(filepath.Join(sessionCwd, target))
}

func shellSpec(command string) (string, []string) {
	if runtime.GOOS == "windows" {
		return "powershell.exe", []string{"-NoLogo", "-NoProfile", "-Command", command}
	}
	return "/bin/bash", []string{"-lc", command}
}

func truncateOutput(v string, max int) string {
	if len(v) <= max {
		return v
	}
	omitted := len(v) - max
	return fmt.Sprintf("%s\n...<truncated %d chars>", v[:max], omitted)
}
