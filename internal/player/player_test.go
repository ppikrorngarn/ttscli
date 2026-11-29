package player

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildPlayCommandDarwin(t *testing.T) {
	cmd, err := buildPlayCommand("darwin", "/tmp/a.mp3", func(string) (string, error) {
		return "/usr/bin/afplay", nil
	})
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	if filepath.Base(cmd.Path) != "afplay" {
		t.Fatalf("expected afplay, got %q", cmd.Path)
	}
}

func TestBuildPlayCommandDarwinMissingAfplay(t *testing.T) {
	_, err := buildPlayCommand("darwin", "/tmp/a.mp3", func(string) (string, error) {
		return "", errors.New("missing")
	})
	if err == nil {
		t.Fatal("expected error when afplay is not available")
	}
}

func TestBuildPlayCommandAppendsFilePathAfterPlayerArgs(t *testing.T) {
	cmd, err := buildPlayCommand("linux", "/tmp/a.mp3", func(file string) (string, error) {
		if file == "ffplay" {
			return "/usr/bin/ffplay", nil
		}
		return "", errors.New("missing")
	})
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	want := []string{"ffplay", "-nodisp", "-autoexit", "-loglevel", "quiet", "/tmp/a.mp3"}
	if len(cmd.Args) != len(want) {
		t.Fatalf("expected args %v, got %v", want, cmd.Args)
	}
	for i := range want {
		if cmd.Args[i] != want[i] {
			t.Fatalf("expected args %v, got %v", want, cmd.Args)
		}
	}
}

func TestDetect(t *testing.T) {
	found := func(players ...string) func(string) (string, error) {
		return func(file string) (string, error) {
			for _, p := range players {
				if file == p {
					return "/usr/bin/" + file, nil
				}
			}
			return "", errors.New("missing")
		}
	}
	tests := []struct {
		name     string
		goos     string
		lookPath func(string) (string, error)
		wantName string
		wantArgs []string
		wantErr  string
	}{
		{name: "darwin afplay", goos: "darwin", lookPath: found("afplay"), wantName: "afplay"},
		{name: "darwin missing", goos: "darwin", lookPath: found(), wantErr: "afplay"},
		{name: "linux prefers mpg123", goos: "linux", lookPath: found("mpg123", "paplay", "ffplay"), wantName: "mpg123", wantArgs: []string{"-q"}},
		{name: "linux falls back to paplay", goos: "linux", lookPath: found("paplay", "ffplay"), wantName: "paplay"},
		{name: "linux falls back to ffplay", goos: "linux", lookPath: found("ffplay"), wantName: "ffplay", wantArgs: []string{"-nodisp", "-autoexit", "-loglevel", "quiet"}},
		{name: "linux no players", goos: "linux", lookPath: found(), wantErr: "no supported audio player found on Linux"},
		{name: "windows prefers mpg123", goos: "windows", lookPath: found("mpg123", "ffplay"), wantName: "mpg123", wantArgs: []string{"-q"}},
		{name: "windows falls back to ffplay", goos: "windows", lookPath: found("ffplay"), wantName: "ffplay", wantArgs: []string{"-nodisp", "-autoexit", "-loglevel", "quiet"}},
		{name: "windows no players", goos: "windows", lookPath: found(), wantErr: "no supported audio player found on Windows"},
		{name: "unsupported platform", goos: "plan9", lookPath: found("afplay"), wantErr: "unsupported platform"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, args, err := Detect(tt.goos, tt.lookPath)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Detect returned error: %v", err)
			}
			if name != tt.wantName {
				t.Errorf("expected player %q, got %q", tt.wantName, name)
			}
			if len(args) != len(tt.wantArgs) {
				t.Fatalf("expected args %v, got %v", tt.wantArgs, args)
			}
			for i := range tt.wantArgs {
				if args[i] != tt.wantArgs[i] {
					t.Fatalf("expected args %v, got %v", tt.wantArgs, args)
				}
			}
		})
	}
}

func TestBuildPlayCommandLinuxFallbackOrder(t *testing.T) {
	lookPath := func(file string) (string, error) {
		if file == "ffplay" {
			return "/usr/bin/ffplay", nil
		}
		return "", errors.New("missing")
	}
	cmd, err := buildPlayCommand("linux", "/tmp/a.mp3", lookPath)
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	if filepath.Base(cmd.Path) != "ffplay" {
		t.Fatalf("expected ffplay, got %q", cmd.Path)
	}
}

func TestBuildPlayCommandLinuxPrefersMpg123(t *testing.T) {
	lookPath := func(file string) (string, error) {
		if file == "mpg123" {
			return "/usr/bin/mpg123", nil
		}
		if file == "paplay" || file == "ffplay" {
			return "/usr/bin/" + file, nil
		}
		return "", errors.New("missing")
	}
	cmd, err := buildPlayCommand("linux", "/tmp/a.mp3", lookPath)
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	if filepath.Base(cmd.Path) != "mpg123" {
		t.Fatalf("expected mpg123, got %q", cmd.Path)
	}
}

func TestBuildPlayCommandLinuxFallsBackToPaplay(t *testing.T) {
	lookPath := func(file string) (string, error) {
		if file == "paplay" {
			return "/usr/bin/paplay", nil
		}
		return "", errors.New("missing")
	}
	cmd, err := buildPlayCommand("linux", "/tmp/a.mp3", lookPath)
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	if filepath.Base(cmd.Path) != "paplay" {
		t.Fatalf("expected paplay, got %q", cmd.Path)
	}
}

func TestBuildPlayCommandLinuxNoPlayers(t *testing.T) {
	_, err := buildPlayCommand("linux", "/tmp/a.mp3", func(string) (string, error) {
		return "", errors.New("missing")
	})
	if err == nil {
		t.Fatal("expected error when no players are available")
	}
}

func TestBuildPlayCommandWindowsPrefersMpg123(t *testing.T) {
	lookPath := func(file string) (string, error) {
		if file == "mpg123" {
			return `C:\tools\mpg123.exe`, nil
		}
		if file == "ffplay" {
			return `C:\tools\ffplay.exe`, nil
		}
		return "", errors.New("missing")
	}
	cmd, err := buildPlayCommand("windows", `C:\Temp\a.mp3`, lookPath)
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	if filepath.Base(cmd.Path) != "mpg123" {
		t.Fatalf("expected mpg123, got %q", cmd.Path)
	}
}

func TestBuildPlayCommandWindowsFallsBackToFfplay(t *testing.T) {
	lookPath := func(file string) (string, error) {
		if file == "ffplay" {
			return `C:\tools\ffplay.exe`, nil
		}
		return "", errors.New("missing")
	}
	cmd, err := buildPlayCommand("windows", `C:\Temp\a.mp3`, lookPath)
	if err != nil {
		t.Fatalf("buildPlayCommand returned error: %v", err)
	}
	if filepath.Base(cmd.Path) != "ffplay" {
		t.Fatalf("expected ffplay, got %q", cmd.Path)
	}
}

func TestBuildPlayCommandWindowsNoPlayers(t *testing.T) {
	_, err := buildPlayCommand("windows", `C:\Temp\a.mp3`, func(string) (string, error) {
		return "", errors.New("missing")
	})
	if err == nil {
		t.Fatal("expected error when no players are available")
	}
}

func TestBuildPlayCommandUnsupportedOS(t *testing.T) {
	_, err := buildPlayCommand("plan9", "/tmp/a.mp3", func(string) (string, error) {
		return "", nil
	})
	if err == nil {
		t.Fatal("expected unsupported platform error")
	}
}

func TestPlayAudioCreateTempError(t *testing.T) {
	reset := stubPlayerDeps()
	defer reset()

	createTempFile = func(dir, pattern string) (*os.File, error) {
		return nil, errors.New("create temp failed")
	}

	err := PlayAudio([]byte("audio"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("expected create temp file error")
	}
}

func TestPlayAudioBuildCommandError(t *testing.T) {
	reset := stubPlayerDeps()
	defer reset()

	playCommand = func(goos, filePath string, lookPath func(file string) (string, error)) (*exec.Cmd, error) {
		return nil, errors.New("build command failed")
	}

	err := PlayAudio([]byte("audio"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "build player command") {
		t.Fatalf("expected build player command error, got: %v", err)
	}
}

func TestPlayAudioWriteTempError(t *testing.T) {
	reset := stubPlayerDeps()
	defer reset()

	writeTempFile = func(_ *os.File, _ []byte) (int, error) {
		return 0, errors.New("write failed")
	}

	err := PlayAudio([]byte("audio"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "write temp file") {
		t.Fatalf("expected write temp file error, got: %v", err)
	}
}

func TestPlayAudioCloseTempError(t *testing.T) {
	reset := stubPlayerDeps()
	defer reset()

	closeCallCount := 0
	closeTempFile = func(_ *os.File) error {
		closeCallCount++
		if closeCallCount == 1 {
			return errors.New("close failed")
		}
		return nil
	}

	err := PlayAudio([]byte("audio"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "close temp file") {
		t.Fatalf("expected close temp file error, got: %v", err)
	}
}

func TestPlayAudioRunCommandError(t *testing.T) {
	reset := stubPlayerDeps()
	defer reset()

	playCommand = func(goos, filePath string, lookPath func(file string) (string, error)) (*exec.Cmd, error) {
		return exec.Command("echo"), nil
	}
	runCommand = func(_ *exec.Cmd) error {
		return errors.New("run failed")
	}

	err := PlayAudio([]byte("audio"), &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "run player command") {
		t.Fatalf("expected run player command error, got: %v", err)
	}
}

func TestPlayAudioRemoveTempWarning(t *testing.T) {
	reset := stubPlayerDeps()
	defer reset()

	playCommand = func(goos, filePath string, lookPath func(file string) (string, error)) (*exec.Cmd, error) {
		return exec.Command("echo"), nil
	}
	runCommand = func(_ *exec.Cmd) error { return nil }
	removeFile = func(_ string) error {
		return errors.New("remove failed")
	}

	var stderr bytes.Buffer
	err := PlayAudio([]byte("audio"), &bytes.Buffer{}, &stderr)
	if err != nil {
		t.Fatalf("expected nil error, got: %v", err)
	}
	if !strings.Contains(stderr.String(), "warning: failed to remove temp file") {
		t.Fatalf("expected cleanup warning in stderr, got: %q", stderr.String())
	}
}

func stubPlayerDeps() func() {
	oldCreateTempFile := createTempFile
	oldWriteTempFile := writeTempFile
	oldCloseTempFile := closeTempFile
	oldRemoveFile := removeFile
	oldCurrentGOOS := currentGOOS
	oldLookPathCmd := lookPathCmd
	oldPlayCommand := playCommand
	oldRunCommand := runCommand

	return func() {
		createTempFile = oldCreateTempFile
		writeTempFile = oldWriteTempFile
		closeTempFile = oldCloseTempFile
		removeFile = oldRemoveFile
		currentGOOS = oldCurrentGOOS
		lookPathCmd = oldLookPathCmd
		playCommand = oldPlayCommand
		runCommand = oldRunCommand
	}
}
