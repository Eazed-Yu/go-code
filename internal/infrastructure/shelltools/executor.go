package shelltools

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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

func (e *Executor) RunCommand(ctx context.Context, sessionCwd, command string, cwd string, timeoutSec int, output agentapp.ToolOutputHandler) (agentapp.ToolExecutionResult, error) {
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

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return agentapp.ToolExecutionResult{}, fmt.Errorf("stdout pipe: %w", err)
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return agentapp.ToolExecutionResult{}, fmt.Errorf("stderr pipe: %w", err)
	}

	var stdoutBuf bytes.Buffer
	var stderrBuf bytes.Buffer
	if err := cmd.Start(); err != nil {
		return agentapp.ToolExecutionResult{}, err
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go streamCommandOutput(&wg, stdoutPipe, &stdoutBuf, "stdout", output)
	go streamCommandOutput(&wg, stderrPipe, &stderrBuf, "stderr", output)

	err = cmd.Wait()
	wg.Wait()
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

func streamCommandOutput(wg *sync.WaitGroup, reader io.Reader, buffer *bytes.Buffer, streamName string, output agentapp.ToolOutputHandler) {
	defer wg.Done()

	bufReader := bufio.NewReader(reader)
	for {
		chunk, err := bufReader.ReadString('\n')
		if chunk != "" {
			buffer.WriteString(chunk)
			if output != nil {
				output(agentapp.ToolOutputEvent{
					StreamName: streamName,
					Content:    chunk,
					Timestamp:  time.Now(),
				})
			}
		}

		if err == nil {
			continue
		}
		if errors.Is(err, io.EOF) {
			return
		}
		if output != nil {
			output(agentapp.ToolOutputEvent{
				StreamName: "system",
				Content:    fmt.Sprintf("%s stream error: %v", streamName, err),
				Timestamp:  time.Now(),
			})
		}
		return
	}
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
