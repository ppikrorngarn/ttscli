package app

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestVoiceExists(t *testing.T) {
	voices := []tts.Voice{{Name: "en-US-Neural2-F"}, {Name: "en-GB-Neural2-B"}}

	if !voiceExists("en-US-Neural2-F", voices) {
		t.Error("expected voice to be found")
	}
	if !voiceExists("EN-US-NEURAL2-F", voices) {
		t.Error("expected case-insensitive match")
	}
	if voiceExists("fr-FR-Neural2-A", voices) {
		t.Error("expected voice to not be found")
	}
	if voiceExists("anything", nil) {
		t.Error("expected false for nil voices slice")
	}
}

func TestPromptLine(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("hello world\n"))
	var stdout bytes.Buffer

	got, err := promptLine(reader, &stdout, "Enter: ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "hello world" {
		t.Errorf("expected %q, got %q", "hello world", got)
	}
	if stdout.String() != "Enter: " {
		t.Errorf("expected prompt to be printed, got %q", stdout.String())
	}
}

func TestPromptLineTrimsWhitespace(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("  value  \n"))
	got, err := promptLine(reader, &bytes.Buffer{}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "value" {
		t.Errorf("expected trimmed value, got %q", got)
	}
}

func TestPromptLineEOF(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader(""))
	got, err := promptLine(reader, &bytes.Buffer{}, "Enter: ")
	if !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF when nothing was read, got %v (value %q)", err, got)
	}
	if got != "" {
		t.Errorf("expected empty value, got %q", got)
	}
}

func TestPromptLineEOFAfterPartialLine(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("n")) // typed, then Ctrl-D without Enter
	got, err := promptLine(reader, &bytes.Buffer{}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "n" {
		t.Errorf("expected partial line to be returned, got %q", got)
	}
}

func TestPromptYesNoAcceptsYes(t *testing.T) {
	for _, input := range []string{"y\n", "Y\n", "yes\n", "YES\n"} {
		reader := bufio.NewReader(strings.NewReader(input))
		got, err := promptYesNo(reader, &bytes.Buffer{}, "?", false)
		if err != nil || !got {
			t.Errorf("input %q: expected true, got %v (err: %v)", input, got, err)
		}
	}
}

func TestPromptYesNoAcceptsNo(t *testing.T) {
	for _, input := range []string{"n\n", "N\n", "no\n", "NO\n"} {
		reader := bufio.NewReader(strings.NewReader(input))
		got, err := promptYesNo(reader, &bytes.Buffer{}, "?", true)
		if err != nil || got {
			t.Errorf("input %q: expected false, got %v (err: %v)", input, got, err)
		}
	}
}

func TestPromptYesNoDefaultYes(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("\n"))
	got, err := promptYesNo(reader, &bytes.Buffer{}, "?", true)
	if err != nil || !got {
		t.Fatalf("expected default true, got %v (err: %v)", got, err)
	}
}

func TestPromptYesNoDefaultNo(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("\n"))
	got, err := promptYesNo(reader, &bytes.Buffer{}, "?", false)
	if err != nil || got {
		t.Fatalf("expected default false, got %v (err: %v)", got, err)
	}
}

func TestPromptYesNoInvalidThenValid(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("maybe\nyes\n"))
	var stdout bytes.Buffer

	got, err := promptYesNo(reader, &stdout, "?", false)
	if err != nil || !got {
		t.Fatalf("expected true after retry, got %v (err: %v)", got, err)
	}
	if !strings.Contains(stdout.String(), "Please enter 'y' for yes or 'n' for no.") {
		t.Error("expected retry message to be printed")
	}
}

func TestPromptYesNoEOFAbortsInsteadOfDefault(t *testing.T) {
	for _, defaultYes := range []bool{true, false} {
		reader := bufio.NewReader(strings.NewReader("")) // Ctrl-D at the prompt
		got, err := promptYesNo(reader, &bytes.Buffer{}, "?", defaultYes)
		if !errors.Is(err, io.EOF) {
			t.Errorf("defaultYes=%v: expected io.EOF abort, got %v", defaultYes, err)
		}
		if got {
			t.Errorf("defaultYes=%v: expected false on EOF, got true", defaultYes)
		}
	}
}

func TestPromptYesNoEOFAfterInvalidInput(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("maybe\n")) // invalid answer, then Ctrl-D
	got, err := promptYesNo(reader, &bytes.Buffer{}, "?", true)
	if !errors.Is(err, io.EOF) || got {
		t.Fatalf("expected io.EOF abort after invalid input, got %v (err: %v)", got, err)
	}
}

func TestPromptPassword(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	readPassword = func() ([]byte, error) { return []byte("secret-api-key"), nil }

	reader := bufio.NewReader(strings.NewReader(""))
	var stdout bytes.Buffer

	got, err := promptPassword(reader, &stdout, "Enter API key: ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "secret-api-key" {
		t.Errorf("expected %q, got %q", "secret-api-key", got)
	}
	if stdout.String() != "Enter API key: \n" {
		t.Errorf("expected prompt and newline, got %q", stdout.String())
	}
}

func TestPromptPasswordTrimsWhitespace(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	readPassword = func() ([]byte, error) { return []byte("  secret  "), nil }

	got, err := promptPassword(bufio.NewReader(strings.NewReader("")), &bytes.Buffer{}, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "secret" {
		t.Errorf("expected trimmed value, got %q", got)
	}
}

func TestPrintVoicesImpl(t *testing.T) {
	voices := []tts.Voice{
		{Name: "en-US-Neural2-F", SsmlGender: "FEMALE", LanguageCodes: []string{"en-US"}},
		{Name: "en-GB-Neural2-B", SsmlGender: "MALE", LanguageCodes: []string{"en-GB"}},
	}
	var buf bytes.Buffer
	printVoicesImpl(&buf, "en-US", voices)
	out := buf.String()
	if !strings.Contains(out, "en-US-Neural2-F") || !strings.Contains(out, "FEMALE") {
		t.Errorf("expected voice details in output, got: %q", out)
	}
	if !strings.Contains(out, "en-US") {
		t.Errorf("expected language code in header, got: %q", out)
	}
}
