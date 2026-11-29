package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestRunSetupCommandSuccess(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return []byte("audio"), nil
			},
		}, nil
	}
	playAudio = func(_ context.Context, audio []byte, stdout, stderr io.Writer) error { return nil }
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }
	// default lang (enter), default voice (enter), no sound check
	setupInput = strings.NewReader("\n\nn\n")

	var stdout bytes.Buffer
	if err := runSetupCommand(&stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Setup complete!") {
		t.Errorf("expected setup complete! message, got: %q", out)
	}
	if !strings.Contains(out, "Created profile: gcp:default") {
		t.Errorf("expected profile creation message, got: %q", out)
	}
}

func TestRunSetupCommandEmptyAPIKey(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	readPassword = func() ([]byte, error) { return []byte(""), nil } // empty API key

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "API Key is required") {
		t.Fatalf("expected api key required error, got: %v", err)
	}
}

func TestRunSetupCommandProfileAlreadyExists(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// stubAppDeps has gcp:default — entering "default" as profile name hits the already-exists path.
	setupInput = strings.NewReader("default\n")

	var stdout bytes.Buffer
	if err := runSetupCommand(&stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "already exists") {
		t.Errorf("expected already exists message, got: %q", stdout.String())
	}
}

func TestRunSetupCommandRejectsInvalidProfileName(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	setupInput = strings.NewReader("bad:name\n")

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile name") {
		t.Fatalf("expected invalid profile name error, got: %v", err)
	}
}

func TestRunSetupCommandVoiceNotAvailable(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-A"}}, nil // different voice
			},
			synthesizeFn: nil,
		}, nil
	}
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }
	// requests en-US-Neural2-F which won't be in the list above
	setupInput = strings.NewReader("\nen-US-Neural2-F\n")

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected voice not available error, got: %v", err)
	}
}

func TestRunSetupCommandInvalidCredentials(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	listCalled := false
	saved := false
	saveConfig = func(config.Config) error { saved = true; return nil }
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			checkCredentialsFn: func(ctx context.Context) error {
				return errors.New("invalid API key")
			},
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				listCalled = true
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
		}, nil
	}
	readPassword = func() ([]byte, error) { return []byte("bad-key"), nil }
	setupInput = strings.NewReader("\n\nn\n")

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "validate provider") || !strings.Contains(err.Error(), "invalid API key") {
		t.Fatalf("expected credential validation error, got: %v", err)
	}
	if listCalled {
		t.Error("expected ListVoices to be skipped when credentials fail")
	}
	if saved {
		t.Error("expected config not to be saved when credentials fail")
	}
}

func TestRunSetupCommandSoundCheck(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return []byte("audio"), nil
			},
		}, nil
	}
	playCalled := false
	playAudio = func(_ context.Context, audio []byte, stdout, stderr io.Writer) error {
		playCalled = true
		return nil
	}
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }
	setupInput = strings.NewReader("\n\ny\n") // say yes to sound check

	if err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !playCalled {
		t.Error("expected playAudio to be called for sound check")
	}
}

func TestRunSetupCommandKeepsExistingActive(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// stubAppDeps config has gcp:default active.
	var saved config.Config
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }
	// profile name "work", default lang (enter), default voice (enter), no sound check
	setupInput = strings.NewReader("work\n\n\nn\n")

	var stdout bytes.Buffer
	if err := runSetupCommand(&stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Created profile: gcp:work") {
		t.Errorf("expected profile creation message, got: %q", stdout.String())
	}
	if saved.ActiveProvider != "gcp" || saved.ActiveProfile != "default" {
		t.Errorf("expected active profile to stay gcp:default, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if _, ok := saved.Profiles["gcp:work"]; !ok {
		t.Error("expected gcp:work to be added to saved config")
	}
	if strings.Contains(stdout.String(), "Status:    Active") {
		t.Errorf("expected no active status for the non-active new profile, got: %q", stdout.String())
	}
}

func TestRunSetupCommandSoundCheckEOFAborts(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				t.Error("EOF at the sound check prompt must not start a billed synthesis")
				return nil, nil
			},
		}, nil
	}
	playAudio = func(ctx context.Context, audio []byte, stdout, stderr io.Writer) error {
		t.Error("EOF at the sound check prompt must not play audio")
		return nil
	}
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }
	// default lang (enter), default voice (enter), then Ctrl-D at the prompt
	setupInput = strings.NewReader("\n\n")

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if !errors.Is(err, io.EOF) {
		t.Fatalf("expected io.EOF abort, got: %v", err)
	}
	if !strings.Contains(err.Error(), "read sound check choice") {
		t.Errorf("expected sound check choice context in error, got: %v", err)
	}
}

// setupLineReader serves one line per Read call and records whether a signal
// context was active at each read, so tests can assert that prompts run with
// default signal handling (Ctrl-C not swallowed).
type setupLineReader struct {
	lines  []string
	pos    int
	active *int
	reads  []bool
}

func (r *setupLineReader) Read(p []byte) (int, error) {
	r.reads = append(r.reads, *r.active > 0)
	if r.pos >= len(r.lines) {
		return 0, io.EOF
	}
	n := copy(p, r.lines[r.pos])
	r.pos++
	return n, nil
}

func TestRunSetupCommandSignalContextScopedToNetworkCalls(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}

	active := 0
	newAppCtx = func() (context.Context, context.CancelFunc) {
		active++
		ctx, cancel := context.WithCancel(context.Background())
		return ctx, func() {
			active--
			cancel()
		}
	}

	input := &setupLineReader{lines: []string{"\n", "\n", "y\n"}, active: &active}
	setupInput = input

	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				if active == 0 {
					t.Error("expected an active signal context during ListVoices")
				}
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				if active == 0 {
					t.Error("expected an active signal context during sound check synthesis")
				}
				return []byte("audio"), nil
			},
		}, nil
	}
	playAudio = func(ctx context.Context, audio []byte, stdout, stderr io.Writer) error {
		if active == 0 {
			t.Error("expected an active signal context during playback")
		}
		return nil
	}
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }

	if err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(input.reads) != 3 {
		t.Fatalf("expected 3 prompt reads (lang, voice, sound check), got %d", len(input.reads))
	}
	for i, wasActive := range input.reads {
		if wasActive {
			t.Errorf("prompt read %d ran while a signal context was active; Ctrl-C would be swallowed", i)
		}
	}
	if active != 0 {
		t.Errorf("expected all signal contexts to be stopped, %d still active", active)
	}
}
