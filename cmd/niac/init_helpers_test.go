package main

import (
	"bufio"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/templates"
)

func TestPrintInitHeader(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("printInitHeader panicked: %v", r)
		}
	}()
	printInitHeader()
}

func TestPrintScenarioDetails(t *testing.T) {
	tmpl := &templates.Template{
		Name:        "test-scenario",
		Description: "Test description",
		UseCase:     "Testing",
	}

	defer func() {
		if r := recover(); r != nil {
			t.Errorf("printScenarioDetails panicked: %v", r)
		}
	}()
	printScenarioDetails(tmpl)
}

func TestPrintInitSuccess(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("printInitSuccess panicked: %v", r)
		}
	}()
	printInitSuccess("test-config.yaml", "basic-network")
}

func TestPrintNextStep(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("printNextStep panicked: %v", r)
		}
	}()
	printNextStep("1", "Test step:", "test command")
}

func TestPromptOutputFileWithArgs(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader(""))
	result, err := promptOutputFile(reader, []string{"custom-output.yaml"})
	if err != nil {
		t.Fatalf("promptOutputFile() error = %v", err)
	}

	if result != "custom-output.yaml" {
		t.Errorf("promptOutputFile() = %q, want %q", result, "custom-output.yaml")
	}
}

func TestConfirmOverwriteIfExistsNoFile(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader(""))
	// Non-existent file should return true without prompting
	result, err := confirmOverwriteIfExists(reader, "/tmp/nonexistent-niac-test-file-999.yaml")
	if err != nil {
		t.Fatalf("confirmOverwriteIfExists() error = %v", err)
	}

	if !result {
		t.Error("Expected true for non-existent file")
	}
}

func TestReadLine(t *testing.T) {
	t.Run("normal input", func(t *testing.T) {
		reader := bufio.NewReader(strings.NewReader("hello world\n"))
		line, err := readLine(reader)
		if err != nil {
			t.Fatalf("readLine() error = %v", err)
		}
		if line != "hello world" {
			t.Errorf("readLine() = %q, want %q", line, "hello world")
		}
	})

	t.Run("input with whitespace", func(t *testing.T) {
		reader := bufio.NewReader(strings.NewReader("  trimmed  \n"))
		line, err := readLine(reader)
		if err != nil {
			t.Fatalf("readLine() error = %v", err)
		}
		if line != "trimmed" {
			t.Errorf("readLine() = %q, want %q", line, "trimmed")
		}
	})

	t.Run("EOF with content", func(t *testing.T) {
		reader := bufio.NewReader(strings.NewReader("no-newline"))
		line, err := readLine(reader)
		if err != nil {
			t.Fatalf("readLine() error = %v", err)
		}
		if line != "no-newline" {
			t.Errorf("readLine() = %q, want %q", line, "no-newline")
		}
	})

	t.Run("EOF empty", func(t *testing.T) {
		reader := bufio.NewReader(strings.NewReader(""))
		_, err := readLine(reader)
		if err == nil {
			t.Error("Expected error for empty EOF")
		}
	})
}
