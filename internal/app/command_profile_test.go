package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestRunProfileListShowsProfiles(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	var stdout bytes.Buffer
	if err := runProfileList(&stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "gcp:default") {
		t.Errorf("expected profile key in output, got: %q", out)
	}
	if !strings.Contains(out, "✓") {
		t.Errorf("expected active marker in output, got: %q", out)
	}
}

func TestRunProfileListNoProfiles(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}

	var stdout bytes.Buffer
	if err := runProfileList(&stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "No profiles configured yet") {
		t.Errorf("expected no profiles message, got: %q", stdout.String())
	}
}

func TestRunProfileListSortedOrder(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// Insertion order deliberately differs from sorted order so a map-range
	// implementation would emit rows in a random order.
	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "gcp",
			ActiveProfile:  "default",
			Profiles: map[string]config.Profile{
				"gcp:work":    {Provider: "gcp", Name: "work"},
				"azure:team":  {Provider: "azure", Name: "team"},
				"gcp:default": {Provider: "gcp", Name: "default"},
				"aws:backup":  {Provider: "aws", Name: "backup"},
			},
		}, nil
	}

	var stdout bytes.Buffer
	if err := runProfileList(&stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()

	// Rows must appear in ascending profile-key order. Each key occurs only in
	// its own row (the footer uses <provider:name> placeholders), so comparing
	// byte offsets is a reliable ordering check.
	wantOrder := []string{"aws:backup", "azure:team", "gcp:default", "gcp:work"}
	prev := -1
	for _, key := range wantOrder {
		idx := strings.Index(out, key)
		if idx < 0 {
			t.Fatalf("expected profile key %q in output, got: %q", key, out)
		}
		if idx <= prev {
			t.Errorf("profile key %q out of order (index %d, previous %d); want ascending %v\noutput: %q", key, idx, prev, wantOrder, out)
		}
		prev = idx
	}
}

func TestRunProfileCommandDispatch(t *testing.T) {
	tests := []struct {
		name       string
		opts       cli.ProfileOpts
		wantOutput string
	}{
		{"list", cli.ProfileOpts{Subcommand: cli.ProfileList}, "gcp:default"},
		{"create", cli.ProfileOpts{Subcommand: cli.ProfileCreate, Create: cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key"}}, "Profile created: gcp:work"},
		{"delete", cli.ProfileOpts{Subcommand: cli.ProfileDelete, Key: "gcp:default"}, "Profile deleted: gcp:default"},
		{"use", cli.ProfileOpts{Subcommand: cli.ProfileUse, Key: "gcp:default"}, "Active profile set to: gcp:default"},
		{"get", cli.ProfileOpts{Subcommand: cli.ProfileGet, Key: "gcp:default"}, "Profile Details"},
		{"set", cli.ProfileOpts{Subcommand: cli.ProfileSet, Key: "gcp:default", Set: cli.ProfileSetOpts{Voice: "en-US-Chirp3-HD-Kore"}}, "Profile updated: gcp:default"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reset := stubAppDeps()
			defer reset()

			var stdout bytes.Buffer
			if err := runProfileCommand(tt.opts, &stdout); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !strings.Contains(stdout.String(), tt.wantOutput) {
				t.Errorf("expected %q in output, got: %q", tt.wantOutput, stdout.String())
			}
		})
	}
}

func TestRunProfileCommandUnsupportedSubcommand(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileOpts{Subcommand: "unknown"}
	err := runProfileCommand(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "unsupported profile subcommand") {
		t.Fatalf("expected unsupported subcommand error, got: %v", err)
	}
}

func TestRunProfileCreateSuccess(t *testing.T) {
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
				return nil, nil
			},
		}, nil
	}

	var stdout bytes.Buffer
	opts := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key"}
	if err := runProfileCreate(opts, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Profile created: gcp:work") {
		t.Errorf("expected creation message, got: %q", stdout.String())
	}
}

func TestRunProfileCreateInvalidCredentials(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	saved := false
	saveConfig = func(config.Config) error { saved = true; return nil }
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			checkCredentialsFn: func(ctx context.Context) error {
				return errors.New("invalid API key")
			},
		}, nil
	}

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "bad-key"}
	err := runProfileCreate(cfg, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "validate provider") || !strings.Contains(err.Error(), "invalid API key") {
		t.Fatalf("expected credential validation error, got: %v", err)
	}
	if saved {
		t.Error("expected config not to be saved when credentials fail")
	}
}

func TestRunProfileCreateValidatesWithoutListVoices(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	checkCalled := false
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			checkCredentialsFn: func(ctx context.Context) error {
				checkCalled = true
				return nil
			},
			// A static or failing voice list (alibaba) must not decide
			// whether the credentials are valid.
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				t.Error("profile create must not use ListVoices for credential validation")
				return nil, errors.New("voices unavailable")
			},
		}, nil
	}

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key"}
	if err := runProfileCreate(cfg, &bytes.Buffer{}); err != nil {
		t.Fatalf("expected CheckCredentials alone to validate the profile, got: %v", err)
	}
	if !checkCalled {
		t.Error("expected profile create to call CheckCredentials")
	}
}

func TestRunProfileCreateNormalizesProviderName(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		if profile.Provider != "gcp" {
			t.Fatalf("expected normalized provider gcp, got %q", profile.Provider)
		}
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}

	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	opts := cli.ProfileCreateOpts{Provider: " GCP ", Name: "work", APIKey: "test-key"}
	if err := runProfileCreate(opts, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, exists := saved.Profiles["gcp:work"]; !exists {
		t.Fatalf("expected normalized profile key gcp:work in saved config, got: %#v", saved.Profiles)
	}
	if !strings.Contains(stdout.String(), "Profile created: gcp:work") {
		t.Errorf("expected normalized creation message, got: %q", stdout.String())
	}
}

func TestRunProfileCreateAlreadyExists(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// stubAppDeps has gcp:default — try to create it again.
	opts := cli.ProfileCreateOpts{Provider: "gcp", Name: "default", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	want := `profile "gcp:default" already exists. Choose a different name or delete it first`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestRunProfileCreateMissingProvider(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileCreateOpts{Name: "work", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--provider is required") {
		t.Fatalf("expected provider required error, got: %v", err)
	}
}

func TestRunProfileCreateMissingName(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileCreateOpts{Provider: "gcp", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--name is required") {
		t.Fatalf("expected name required error, got: %v", err)
	}
}

func TestRunProfileCreateRejectsInvalidProvider(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileCreateOpts{Provider: "gc:p", Name: "work", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid provider") {
		t.Fatalf("expected invalid provider error, got: %v", err)
	}
}

func TestRunProfileCreateRejectsUnimplementedProvider(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	providerCalled := false
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		providerCalled = true
		return nil, nil
	}

	opts := cli.ProfileCreateOpts{Provider: "aws", Name: "work", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	want := `provider "aws" is not yet implemented. Available today: gcp`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
	if providerCalled {
		t.Fatal("expected provider initialization to be skipped for unimplemented provider")
	}
}

func TestRunProfileCreateRejectsUnknownProvider(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	providerCalled := false
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		providerCalled = true
		return nil, nil
	}

	opts := cli.ProfileCreateOpts{Provider: "openai", Name: "work", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	want := `unsupported provider "openai". Supported providers: gcp`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
	if providerCalled {
		t.Fatal("expected provider initialization to be skipped for unsupported provider")
	}
}

func TestRunProfileCreateRejectsInvalidProfileName(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileCreateOpts{Provider: "gcp", Name: "wo:rk", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile name") {
		t.Fatalf("expected invalid profile name error, got: %v", err)
	}
}

func TestRunProfileCreateRejectsWhitespaceOnlyName(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileCreateOpts{Provider: "gcp", Name: "   ", APIKey: "test-key"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--name is required") {
		t.Fatalf("expected name required error, got: %v", err)
	}
}

func TestRunProfileCreateMissingAPIKey(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	lookupEnv = func(string) string { return "" }

	opts := cli.ProfileCreateOpts{Provider: "gcp", Name: "work"}
	err := runProfileCreate(opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--api-key is required") {
		t.Fatalf("expected api-key required error, got: %v", err)
	}
}

func TestRunProfileCreateAPIKeyFromEnv(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	env := map[string]string{"TTSCLI_CRED_API_KEY": "key-env"}
	lookupEnv = func(key string) string { return env[key] }

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return &fakeTTSClient{
			listVoicesFn: func(context.Context, string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
		}, nil
	}

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work"}
	if err := runProfileCreate(cfg, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if builtFrom.Credentials["apiKey"] != "key-env" {
		t.Errorf("expected apiKey from environment, got %+v", builtFrom.Credentials)
	}
}

func TestRunProfileCreateAPIKeyFlagWinsOverEnv(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	env := map[string]string{"TTSCLI_CRED_API_KEY": "key-env"}
	lookupEnv = func(key string) string { return env[key] }

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return &fakeTTSClient{
			listVoicesFn: func(context.Context, string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
		}, nil
	}

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "key-flag"}
	if err := runProfileCreate(cfg, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if builtFrom.Credentials["apiKey"] != "key-flag" {
		t.Errorf("expected --api-key to win over environment, got %+v", builtFrom.Credentials)
	}
}

func TestCredentialEnvVar(t *testing.T) {
	tests := []struct {
		key  string
		want string
	}{
		{"apiKey", "TTSCLI_CRED_API_KEY"},
		{"accessKeyId", "TTSCLI_CRED_ACCESS_KEY_ID"},
		{"secretAccessKey", "TTSCLI_CRED_SECRET_ACCESS_KEY"},
		{"accessKeySecret", "TTSCLI_CRED_ACCESS_KEY_SECRET"},
		{"subscriptionKey", "TTSCLI_CRED_SUBSCRIPTION_KEY"},
		{"appKey", "TTSCLI_CRED_APP_KEY"},
		{"region", "TTSCLI_CRED_REGION"},
		{"url", "TTSCLI_CRED_URL"},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			if got := credentialEnvVar(tt.key); got != tt.want {
				t.Errorf("credentialEnvVar(%q) = %q, want %q", tt.key, got, tt.want)
			}
		})
	}
}

func TestRunProfileDeleteSuccess(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	if err := runProfileDelete("gcp:default", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, exists := saved.Profiles["gcp:default"]; exists {
		t.Error("expected profile to be removed from saved config")
	}
	if !strings.Contains(stdout.String(), "Profile deleted: gcp:default") {
		t.Errorf("expected deletion message, got: %q", stdout.String())
	}
}

func TestRunProfileDeleteNotFound(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	err := runProfileDelete("gcp:nonexistent", &bytes.Buffer{})
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestRunProfileDeleteActiveProfileCleared(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// Only one profile, active.
	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "gcp",
			ActiveProfile:  "default",
			Profiles: map[string]config.Profile{
				"gcp:default": {Provider: "gcp", Name: "default"},
			},
		}, nil
	}
	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	if err := runProfileDelete("gcp:default", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ActiveProvider != "" || saved.ActiveProfile != "" {
		t.Errorf("expected active profile to be cleared, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
}

func TestRunProfileDeleteActiveSwitchesToRemaining(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// Two profiles; the active one is deleted. Post-delete only gcp:work remains,
	// so the map iteration target is deterministic.
	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "gcp",
			ActiveProfile:  "default",
			Profiles: map[string]config.Profile{
				"gcp:default": {Provider: "gcp", Name: "default"},
				"gcp:work":    {Provider: "gcp", Name: "work"},
			},
		}, nil
	}
	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	if err := runProfileDelete("gcp:default", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ActiveProvider != "gcp" || saved.ActiveProfile != "work" {
		t.Errorf("expected active profile switched to gcp:work, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if _, exists := saved.Profiles["gcp:default"]; exists {
		t.Error("expected gcp:default to be removed from saved config")
	}
	if _, exists := saved.Profiles["gcp:work"]; !exists {
		t.Error("expected gcp:work to remain in saved config")
	}
	if !strings.Contains(stdout.String(), "Switched active profile to: gcp:work") {
		t.Errorf("expected switch message, got: %q", stdout.String())
	}
}

func TestRunProfileDeleteActiveSwitchesToLowestKey(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// Several profiles remain after deleting the active one; the switch must
	// pick the lowest key deterministically, not an arbitrary map entry.
	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "gcp",
			ActiveProfile:  "default",
			Profiles: map[string]config.Profile{
				"gcp:default": {Provider: "gcp", Name: "default"},
				"gcp:work":    {Provider: "gcp", Name: "work"},
				"azure:team":  {Provider: "azure", Name: "team"},
				"aws:backup":  {Provider: "aws", Name: "backup"},
			},
		}, nil
	}
	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	if err := runProfileDelete("gcp:default", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ActiveProvider != "aws" || saved.ActiveProfile != "backup" {
		t.Errorf("expected active profile switched to aws:backup (lowest remaining key), got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if !strings.Contains(stdout.String(), "Switched active profile to: aws:backup") {
		t.Errorf("expected switch message for aws:backup, got: %q", stdout.String())
	}
}

func TestRunProfileUseSuccess(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{
			Profiles: map[string]config.Profile{
				"gcp:default": {Provider: "gcp", Name: "default"},
				"gcp:work":    {Provider: "gcp", Name: "work"},
			},
		}, nil
	}
	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	if err := runProfileUse("gcp:work", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ActiveProvider != "gcp" || saved.ActiveProfile != "work" {
		t.Errorf("expected active profile gcp:work, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if !strings.Contains(stdout.String(), "Active profile set to: gcp:work") {
		t.Errorf("expected confirmation message, got: %q", stdout.String())
	}
}

func TestRunProfileUseInvalidFormat(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	err := runProfileUse("invalid-format", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid format error, got: %v", err)
	}
}

func TestRunProfileDeleteInvalidFormat(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	err := runProfileDelete("gcp", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
}

func TestRunProfileUseNotFound(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	err := runProfileUse("gcp:nonexistent", &bytes.Buffer{})
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestRunProfileGetSuccess(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	var stdout bytes.Buffer
	if err := runProfileGet("gcp:default", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Provider:") || !strings.Contains(out, "Name:") {
		t.Errorf("expected profile details, got: %q", out)
	}
}

func TestRunProfileGetNotFound(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	err := runProfileGet("gcp:nonexistent", &bytes.Buffer{})
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestRunProfileGetInvalidFormat(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	err := runProfileGet("gcp:", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
}

func TestRunProfileGetMasksAPIKey(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	var stdout bytes.Buffer
	if err := runProfileGet("gcp:default", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(stdout.String(), "test-api-key") {
		t.Error("expected API key to be masked in output")
	}
}

func TestRunProfileSetVoice(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	opts := cli.ProfileSetOpts{Voice: "en-US-Chirp3-HD-Kore"}
	if err := runProfileSet("gcp:default", opts, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Profiles["gcp:default"].Defaults["voice"] != "en-US-Chirp3-HD-Kore" {
		t.Errorf("expected voice to be updated, got %q", saved.Profiles["gcp:default"].Defaults["voice"])
	}
	if !strings.Contains(stdout.String(), "Profile updated: gcp:default") {
		t.Errorf("expected update message, got: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "en-US-Chirp3-HD-Kore") {
		t.Errorf("expected voice name in output, got: %q", stdout.String())
	}
}

func TestRunProfileSetLang(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	opts := cli.ProfileSetOpts{Lang: "en-GB"}
	if err := runProfileSet("gcp:default", opts, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Profiles["gcp:default"].Defaults["lang"] != "en-GB" {
		t.Errorf("expected lang to be updated, got %q", saved.Profiles["gcp:default"].Defaults["lang"])
	}
	// voice should be untouched
	if saved.Profiles["gcp:default"].Defaults["voice"] != "en-US-Neural2-F" {
		t.Errorf("expected voice to remain unchanged, got %q", saved.Profiles["gcp:default"].Defaults["voice"])
	}
}

func TestRunProfileSetVoiceAndLang(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	var saved config.Config
	saveConfig = func(cfg config.Config) error {
		saved = cfg
		return nil
	}

	var stdout bytes.Buffer
	opts := cli.ProfileSetOpts{Voice: "en-US-Chirp3-HD-Kore", Lang: "en-US"}
	if err := runProfileSet("gcp:default", opts, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.Profiles["gcp:default"].Defaults["voice"] != "en-US-Chirp3-HD-Kore" {
		t.Errorf("expected voice updated, got %q", saved.Profiles["gcp:default"].Defaults["voice"])
	}
	if saved.Profiles["gcp:default"].Defaults["lang"] != "en-US" {
		t.Errorf("expected lang updated, got %q", saved.Profiles["gcp:default"].Defaults["lang"])
	}
}

func TestRunProfileSetNotFound(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileSetOpts{Voice: "en-US-Chirp3-HD-Kore"}
	err := runProfileSet("gcp:nonexistent", opts, &bytes.Buffer{})
	want := `profile "gcp:nonexistent" not found. Run 'ttscli profile list' to see available profiles`
	if err == nil || err.Error() != want {
		t.Fatalf("expected %q, got: %v", want, err)
	}
}

func TestRunProfileSetInvalidFormat(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	opts := cli.ProfileSetOpts{Voice: "en-US-Chirp3-HD-Kore"}
	err := runProfileSet("invalid", opts, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid profile key") {
		t.Fatalf("expected invalid profile key error, got: %v", err)
	}
}

func TestRunProfileCreateValidatesDefaultVoice(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	var askedLang string
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				askedLang = lang
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
		}, nil
	}
	saveCalled := false
	saveConfig = func(config.Config) error { saveCalled = true; return nil }

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key", Voice: "xx-XX-NotReal"}
	err := runProfileCreate(cfg, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected voice not available error, got: %v", err)
	}
	if askedLang != "en-US" {
		t.Errorf("expected voice validated against provider default lang en-US, got %q", askedLang)
	}
	if saveCalled {
		t.Error("expected config not to be saved when voice validation fails")
	}
}

func TestRunProfileCreateStoresValidatedVoice(t *testing.T) {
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
		}, nil
	}
	var saved config.Config
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key", Voice: "en-US-Neural2-F"}
	if err := runProfileCreate(cfg, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := saved.Profiles["gcp:work"].Defaults["voice"]; got != "en-US-Neural2-F" {
		t.Errorf("expected validated voice stored, got %q", got)
	}
}

func TestRunProfileCreateSetsActiveWhenNone(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	var saved config.Config
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }

	var stdout bytes.Buffer
	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key"}
	if err := runProfileCreate(cfg, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ActiveProvider != "gcp" || saved.ActiveProfile != "work" {
		t.Errorf("expected first profile to become active, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if !strings.Contains(stdout.String(), "Profile set as active.") {
		t.Errorf("expected active confirmation, got: %q", stdout.String())
	}
}

func TestRunProfileCreateKeepsExistingActive(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// stubAppDeps config has gcp:default active.
	var saved config.Config
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }

	var stdout bytes.Buffer
	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "test-key"}
	if err := runProfileCreate(cfg, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if saved.ActiveProvider != "gcp" || saved.ActiveProfile != "default" {
		t.Errorf("expected active profile to stay gcp:default, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if strings.Contains(stdout.String(), "Profile set as active.") {
		t.Errorf("expected no active confirmation, got: %q", stdout.String())
	}
}
