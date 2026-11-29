package player

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
)

const tempAudioPattern = "ttscli-*.mp3"

var (
	createTempFile = os.CreateTemp
	writeTempFile  = func(f *os.File, audioBytes []byte) (int, error) { return f.Write(audioBytes) }
	closeTempFile  = func(f *os.File) error { return f.Close() }
	removeFile     = os.Remove
	currentGOOS    = func() string { return runtime.GOOS }
	lookPathCmd    = exec.LookPath
	playCommand    = buildPlayCommand
	runCommand     = func(cmd *exec.Cmd) error { return cmd.Run() }
)

// PlayAudio plays audioBytes with the platform player. The player command is
// bound to ctx, so cancelling ctx (Ctrl-C, SIGTERM) stops playback.
func PlayAudio(ctx context.Context, audioBytes []byte, stdout, stderr io.Writer) error {
	tmpFile, err := createTempFile("", tempAudioPattern)
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpFilePath := tmpFile.Name()
	defer func() {
		if err := removeFile(tmpFilePath); err != nil {
			fmt.Fprintf(stderr, "warning: failed to remove temp file %s: %v\n", tmpFilePath, err)
		}
	}()

	if _, err := writeTempFile(tmpFile, audioBytes); err != nil {
		_ = closeTempFile(tmpFile)
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := closeTempFile(tmpFile); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}

	cmd, err := playCommand(ctx, currentGOOS(), tmpFilePath, lookPathCmd)
	if err != nil {
		return fmt.Errorf("build player command: %w", err)
	}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := runCommand(cmd); err != nil {
		return fmt.Errorf("run player command: %w", err)
	}
	return nil
}

// playerCandidate pairs an audio player binary with the arguments that must
// precede the audio file path.
type playerCandidate struct {
	name string
	args []string
}

// Detect reports the first available audio player for goos and the arguments
// that precede the audio file path. It is the single source of truth for
// player selection, shared by PlayAudio and the doctor command.
func Detect(goos string, lookPath func(file string) (string, error)) (string, []string, error) {
	var candidates []playerCandidate
	var missing string
	switch goos {
	case "darwin":
		candidates = []playerCandidate{{name: "afplay"}}
		missing = "afplay command not found"
	case "linux":
		candidates = []playerCandidate{
			{name: "mpg123", args: []string{"-q"}},
			{name: "paplay"},
			{name: "ffplay", args: []string{"-nodisp", "-autoexit", "-loglevel", "quiet"}},
		}
		missing = "no supported audio player found on Linux (requires mpg123, paplay, or ffplay)"
	case "windows":
		candidates = []playerCandidate{
			{name: "mpg123", args: []string{"-q"}},
			{name: "ffplay", args: []string{"-nodisp", "-autoexit", "-loglevel", "quiet"}},
		}
		missing = "no supported audio player found on Windows (requires mpg123 or ffplay)"
	default:
		return "", nil, fmt.Errorf("unsupported platform for audio playback: %s", goos)
	}
	for _, candidate := range candidates {
		if _, err := lookPath(candidate.name); err == nil {
			return candidate.name, candidate.args, nil
		}
	}
	return "", nil, errors.New(missing)
}

func buildPlayCommand(ctx context.Context, goos, filePath string, lookPath func(file string) (string, error)) (*exec.Cmd, error) {
	name, args, err := Detect(goos, lookPath)
	if err != nil {
		return nil, err
	}
	cmdArgs := make([]string, 0, len(args)+1)
	cmdArgs = append(cmdArgs, args...)
	cmdArgs = append(cmdArgs, filePath)
	return exec.CommandContext(ctx, name, cmdArgs...), nil
}
