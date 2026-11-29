package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/app"
	"github.com/ppikrorngarn/ttscli/internal/cli"
)

func TestRunMainSuccess(t *testing.T) {
	reset := stubMainDeps()
	defer reset()

	runApp = func(args []string, stdout, stderr io.Writer) error {
		return nil
	}

	code := runMain([]string{"speak", "--text", "hello"}, &bytes.Buffer{}, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
}

func TestRunMainHelpError(t *testing.T) {
	reset := stubMainDeps()
	defer reset()

	runApp = func(args []string, stdout, stderr io.Writer) error {
		return flag.ErrHelp
	}

	var stderr bytes.Buffer
	code := runMain([]string{"--help"}, &bytes.Buffer{}, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr for help, got %q", stderr.String())
	}
}

func TestRunMainError(t *testing.T) {
	reset := stubMainDeps()
	defer reset()

	runApp = func(args []string, stdout, stderr io.Writer) error {
		return errors.New("boom")
	}

	var stderr bytes.Buffer
	code := runMain([]string{"--bad"}, &bytes.Buffer{}, &stderr)
	if code != 1 {
		t.Fatalf("expected exit code 1, got %d", code)
	}
	if !strings.Contains(stderr.String(), "Error: boom") {
		t.Fatalf("expected stderr error output, got %q", stderr.String())
	}
	if strings.Contains(stderr.String(), "Run 'ttscli --help'") {
		t.Fatalf("expected no help hint for a runtime error, got %q", stderr.String())
	}
}

func TestRunMainErrorClassification(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantText string
		wantHint bool
	}{
		{
			name:     "runtime error has no help hint",
			err:      errors.New("network timeout"),
			wantText: "Error: network timeout",
			wantHint: false,
		},
		{
			name:     "usage error shows help hint",
			err:      &cli.UsageError{Err: errors.New("unknown command")},
			wantText: "Error: unknown command",
			wantHint: true,
		},
		{
			name:     "wrapped usage error shows help hint",
			err:      fmt.Errorf("parse: %w", &cli.UsageError{Err: errors.New("text is required")}),
			wantText: "Error: parse: text is required",
			wantHint: true,
		},
		{
			name:     "doctor checks failed exits silently",
			err:      app.ErrChecksFailed,
			wantText: "",
			wantHint: false,
		},
		{
			name:     "wrapped doctor checks failed exits silently",
			err:      fmt.Errorf("doctor: %w", app.ErrChecksFailed),
			wantText: "",
			wantHint: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reset := stubMainDeps()
			defer reset()

			runApp = func(args []string, stdout, stderr io.Writer) error {
				return tt.err
			}

			var stderr bytes.Buffer
			code := runMain([]string{"speak"}, &bytes.Buffer{}, &stderr)
			if code != 1 {
				t.Fatalf("expected exit code 1, got %d", code)
			}
			out := stderr.String()
			if tt.wantText == "" {
				if out != "" {
					t.Fatalf("expected empty stderr, got %q", out)
				}
				return
			}
			if !strings.Contains(out, tt.wantText) {
				t.Fatalf("expected stderr to contain %q, got %q", tt.wantText, out)
			}
			hasHint := strings.Contains(out, "Run 'ttscli --help' for usage information.")
			if hasHint != tt.wantHint {
				t.Fatalf("help hint present=%v, want %v (stderr %q)", hasHint, tt.wantHint, out)
			}
		})
	}
}

func TestRunMainVersionSkipsAppRun(t *testing.T) {
	reset := stubMainDeps()
	defer reset()

	version = "1.2.3"
	commit = "abc1234"
	date = "2026-04-12T00:00:00Z"

	runAppCalled := false
	runApp = func(args []string, stdout, stderr io.Writer) error {
		runAppCalled = true
		return nil
	}

	var stdout bytes.Buffer
	code := runMain([]string{"--version"}, &stdout, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if runAppCalled {
		t.Fatal("expected runApp not to be called for --version")
	}
	out := stdout.String()
	if !strings.Contains(out, "version=1.2.3") || !strings.Contains(out, "commit=abc1234") {
		t.Fatalf("unexpected version output: %q", out)
	}
}

func TestRunMainVersionAsFlagValue(t *testing.T) {
	reset := stubMainDeps()
	defer reset()

	var gotArgs []string
	runApp = func(args []string, stdout, stderr io.Writer) error {
		gotArgs = args
		return nil
	}

	var stdout bytes.Buffer
	args := []string{"speak", "--text", "--version"}
	code := runMain(args, &stdout, &bytes.Buffer{})
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d", code)
	}
	if !slices.Equal(gotArgs, args) {
		t.Fatalf("expected runApp to receive %v, got %v", args, gotArgs)
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no version output, got %q", stdout.String())
	}
}

func TestHasVersionFlag(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want bool
	}{
		{name: "exact flag", args: []string{"--version"}, want: true},
		{name: "assigned true", args: []string{"--version=true"}, want: true},
		{name: "assigned false", args: []string{"--version=false"}, want: false},
		{name: "missing", args: []string{"speak", "--text", "hello"}, want: false},
		{name: "empty args", args: nil, want: false},
		{name: "flag value", args: []string{"speak", "--text", "--version"}, want: false},
		{name: "flag value assigned form", args: []string{"speak", "--text", "--version=true"}, want: false},
		{name: "after command", args: []string{"speak", "--version"}, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasVersionFlag(tt.args); got != tt.want {
				t.Fatalf("hasVersionFlag(%v)=%v, want %v", tt.args, got, tt.want)
			}
		})
	}
}

func stubMainDeps() func() {
	oldRunApp := runApp
	oldVersion := version
	oldCommit := commit
	oldDate := date
	return func() {
		runApp = oldRunApp
		version = oldVersion
		commit = oldCommit
		date = oldDate
	}
}
