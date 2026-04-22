package shelltools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditFileCreateNewFile(t *testing.T) {
	root := t.TempDir()
	exec := NewExecutor(1024)

	result, err := exec.EditFile(context.Background(), root, "nested/example.txt", "", "hello\nworld\n", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected success, got %+v", result)
	}

	data, readErr := os.ReadFile(filepath.Join(root, "nested", "example.txt"))
	if readErr != nil {
		t.Fatalf("read file: %v", readErr)
	}
	if string(data) != "hello\nworld\n" {
		t.Fatalf("unexpected file content: %q", string(data))
	}
}

func TestEditFileReplaceSingleOccurrence(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "main.go")
	if err := os.WriteFile(path, []byte("package main\n\nfunc main() {\n\tprintln(\"old\")\n}\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	exec := NewExecutor(1024)
	result, err := exec.EditFile(context.Background(), root, "main.go", "println(\"old\")", "println(\"new\")", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected success, got %+v", result)
	}

	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read file: %v", readErr)
	}
	if !strings.Contains(string(data), "println(\"new\")") {
		t.Fatalf("replacement not applied: %q", string(data))
	}
}

func TestEditFileRejectAmbiguousReplace(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "dup.txt")
	if err := os.WriteFile(path, []byte("x\nx\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	exec := NewExecutor(1024)
	result, err := exec.EditFile(context.Background(), root, "dup.txt", "x", "y", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.OK {
		t.Fatalf("expected failure, got %+v", result)
	}
	if !strings.Contains(result.Message, "found 2 matches") {
		t.Fatalf("unexpected message: %s", result.Message)
	}
}

func TestEditFileReplaceAllPreservesCRLF(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "windows.txt")
	if err := os.WriteFile(path, []byte("a\r\na\r\n"), 0o644); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	exec := NewExecutor(1024)
	result, err := exec.EditFile(context.Background(), root, "windows.txt", "a", "b", true)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !result.OK {
		t.Fatalf("expected success, got %+v", result)
	}

	data, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("read file: %v", readErr)
	}
	if string(data) != "b\r\nb\r\n" {
		t.Fatalf("unexpected file content: %q", string(data))
	}
}
