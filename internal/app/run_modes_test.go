package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestRunSpeakMode(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeSpeak, Speech: cli.SpeechOpts{Text: "hello", Lang: "en-US", Voice: "en-US-Neural2-F"}}, nil
	}
	playCalled := false
	playAudio = func(ctx context.Context, audio []byte, stdout, stderr io.Writer) error {
		playCalled = true
		return nil
	}

	if err := Run([]string{"speak", "--text", "hello"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !playCalled {
		t.Error("expected playAudio to be called for speak mode")
	}
}

func TestRunSaveMode(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeSave, Save: cli.SaveOpts{SpeechOpts: cli.SpeechOpts{Text: "hello", Lang: "en-US", Voice: "en-US-Neural2-F"}, Out: "out.mp3"}}, nil
	}
	var savedPath string
	writeFile = func(path string, data []byte, _ os.FileMode) error {
		savedPath = path
		return nil
	}

	if err := Run([]string{"save", "--text", "hello", "--out", "out.mp3"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if savedPath != "out.mp3" {
		t.Errorf("expected file saved to out.mp3, got %q", savedPath)
	}
}

func TestRunProfileFlag(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeVoices, Voices: cli.VoicesOpts{Lang: "en-US", Profile: "gcp:default"}}, nil
	}

	if err := Run([]string{"voices", "--profile", "gcp:default"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}

func TestRunProfileFlagInvalidFormat(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeVoices, Voices: cli.VoicesOpts{Lang: "en-US", Profile: "gcp"}}, nil
	}

	err := Run([]string{"voices", "--profile", "gcp"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
	var usageErr *cli.UsageError
	if !errors.As(err, &usageErr) {
		t.Fatalf("expected invalid --profile to be a usage error, got %T: %v", err, err)
	}
}

func TestRunProfileSelection(t *testing.T) {
	tests := []struct {
		name           string
		profileFlag    string
		activeProvider string
		activeProfile  string
		wantKey        string
		wantErr        string
	}{
		{"active profile when no flag", "", "gcp", "default", "gcp:default", ""},
		{"flag overrides active profile", "gcp:work", "gcp", "default", "gcp:work", ""},
		{"flag works without active profile", "gcp:default", "", "", "gcp:default", ""},
		{"flag with unknown profile", "gcp:missing", "gcp", "default", "", `get profile "gcp:missing"`},
		{"no active provider", "", "", "default", "", "no active profile"},
		{"no active profile name", "", "gcp", "", "", "no active profile"},
		{"no active profile at all", "", "", "", "", "no active profile"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reset := stubAppDeps()
			defer reset()

			parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
				return cli.Command{Mode: cli.ModeVoices, Voices: cli.VoicesOpts{Lang: "en-US", Profile: tt.profileFlag}}, nil
			}
			loadConfig = func() (config.Config, error) {
				return config.Config{
					ActiveProvider: tt.activeProvider,
					ActiveProfile:  tt.activeProfile,
					Profiles: map[string]config.Profile{
						"gcp:default": {Provider: "gcp", Name: "default"},
						"gcp:work":    {Provider: "gcp", Name: "work"},
					},
				}, nil
			}
			var gotKey string
			newProvider = func(profile config.Profile) (tts.Provider, error) {
				gotKey = profile.Provider + ":" + profile.Name
				return &fakeTTSClient{
					listVoicesFn: func(ctx context.Context, langCode string) ([]tts.Voice, error) {
						return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
					},
					synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
						return nil, nil
					},
				}, nil
			}

			err := Run([]string{"voices"}, &bytes.Buffer{}, &bytes.Buffer{})
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("expected error containing %q, got: %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Run returned error: %v", err)
			}
			if gotKey != tt.wantKey {
				t.Errorf("expected provider built from %q, got %q", tt.wantKey, gotKey)
			}
		})
	}
}

func TestRunSynthesizeError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeSpeak, Speech: cli.SpeechOpts{Text: "hello", Lang: "en-US", Voice: "en-US-Neural2-F"}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return nil, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, errors.New("upstream rejected")
			},
		}, nil
	}

	err := Run([]string{"speak", "--text", "hello"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "synthesize speech: upstream rejected") {
		t.Fatalf("expected synthesize error wrapped, got: %v", err)
	}
	var usageErr *cli.UsageError
	if errors.As(err, &usageErr) {
		t.Fatalf("runtime failure must not be a usage error, got: %v", err)
	}
}

func TestRunListVoicesError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeVoices, Voices: cli.VoicesOpts{Lang: "en-US"}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return nil, errors.New("network timeout")
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}

	err := Run([]string{"voices"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "list voices: network timeout") {
		t.Fatalf("expected list voices error wrapped, got: %v", err)
	}
	var usageErr *cli.UsageError
	if errors.As(err, &usageErr) {
		t.Fatalf("runtime failure must not be a usage error, got: %v", err)
	}
}

func TestRunSaveWriteFileError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeSave, Save: cli.SaveOpts{SpeechOpts: cli.SpeechOpts{Text: "hello", Lang: "en-US", Voice: "en-US-Neural2-F"}, Out: "out.mp3"}}, nil
	}
	writeFile = func(path string, data []byte, _ os.FileMode) error {
		return errors.New("disk full")
	}

	err := Run([]string{"save", "--text", "hello", "--out", "out.mp3"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "save audio file: disk full") {
		t.Fatalf("expected writeFile error wrapped, got: %v", err)
	}
	if !strings.Contains(err.Error(), "disk full") {
		t.Errorf("expected underlying cause in error, got: %v", err)
	}
}

func TestRunPlayAudioError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeSpeak, Speech: cli.SpeechOpts{Text: "hello", Lang: "en-US", Voice: "en-US-Neural2-F"}}, nil
	}
	playAudio = func(ctx context.Context, audio []byte, stdout, stderr io.Writer) error {
		return errors.New("no audio device")
	}

	err := Run([]string{"speak", "--text", "hello"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "play audio: no audio device") {
		t.Fatalf("expected playAudio error wrapped, got: %v", err)
	}
	if !strings.Contains(err.Error(), "no audio device") {
		t.Errorf("expected underlying cause in error, got: %v", err)
	}
}

func TestRunPlayAudioReceivesSignalContext(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeSpeak, Speech: cli.SpeechOpts{Text: "hello", Lang: "en-US", Voice: "en-US-Neural2-F"}}, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	newAppCtx = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	playAudio = func(gotCtx context.Context, audio []byte, stdout, stderr io.Writer) error {
		if gotCtx != ctx {
			t.Error("expected playAudio to receive the app signal context")
		}
		return nil
	}

	if err := Run([]string{"speak", "--text", "hello"}, &bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
}

func TestRunNoActiveProfile(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeVoices, Voices: cli.VoicesOpts{Lang: "en-US"}}, nil
	}
	loadConfig = func() (config.Config, error) {
		return config.Config{
			Profiles: map[string]config.Profile{
				"gcp:default": {Provider: "gcp", Name: "default"},
			},
		}, nil
	}

	err := Run([]string{"voices"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "no active profile") {
		t.Fatalf("expected no active profile error, got: %v", err)
	}
}
