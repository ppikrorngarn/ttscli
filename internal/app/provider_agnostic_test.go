package app

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

// These tests register a fake second provider and drive setup and the profile
// commands through it. Nothing here mentions gcp-specific prompts or fields,
// which is the point: adding a provider must not require touching app code.

func TestRunSetupCommandPromptsForProviderWhenSeveral(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	var saved config.Config
	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return fakeSpec.New(nil, nil)
	}
	readPassword = func() ([]byte, error) { return []byte("tok-1234"), nil }
	// provider, region, default lang (enter), default voice (enter), no sound check
	setupInput = strings.NewReader("fake\neastus\n\n\nn\n")

	var stdout bytes.Buffer
	if err := runSetupCommand(&stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{
		"Available providers: fake, gcp",
		"Provider [gcp]:",
		"create a Fake Speech profile",
		"Enter your Fake Speech token:",
		"Fake Speech region:",
		"built-in defaults (xx-XX / xx-XX-Fake-1)",
		"Created profile: fake:default",
		"Token:     ****1234",
		"Region:    eastus",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got:\n%s", want, out)
		}
	}
	if strings.Contains(out, "tok-1234") {
		t.Error("secret credential leaked into setup output")
	}
	if builtFrom.Provider != "fake" || builtFrom.Credentials["token"] != "tok-1234" || builtFrom.Credentials["region"] != "eastus" {
		t.Errorf("provider built from unexpected profile: %+v", builtFrom)
	}
	if saved.ActiveProvider != "fake" || saved.ActiveProfile != "default" {
		t.Errorf("expected fake:default to become active, got %s:%s", saved.ActiveProvider, saved.ActiveProfile)
	}
	if got := saved.Profiles["fake:default"].Defaults["voice"]; got != "xx-XX-Fake-1" {
		t.Errorf("expected provider default voice, got %q", got)
	}
}

func TestRunSetupCommandProviderDefaultsToGCPOnEnter(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(context.Context, string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-US-Neural2-F"}}, nil
			},
		}, nil
	}
	readPassword = func() ([]byte, error) { return []byte("my-api-key"), nil }
	// provider (enter = gcp), default lang, default voice, no sound check
	setupInput = strings.NewReader("\n\n\nn\n")

	var stdout bytes.Buffer
	if err := runSetupCommand(&stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Created profile: gcp:default") {
		t.Errorf("expected gcp profile, got: %s", stdout.String())
	}
}

func TestRunSetupCommandProviderDefaultsToMarkedDefaultNotGCP(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()
	// The registry (not the app) decides the default; here it is the fake
	// provider, proving setup no longer hardcodes gcp.
	defaultProviderName = func() string { return "fake" }

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return fakeSpec.New(nil, nil)
	}
	readPassword = func() ([]byte, error) { return []byte("tok-1234"), nil }
	// provider (enter = fake), region, default lang (enter), default voice (enter), no sound check
	setupInput = strings.NewReader("\neastus\n\n\nn\n")

	var stdout bytes.Buffer
	if err := runSetupCommand(&stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Provider [fake]:") {
		t.Errorf("expected fake as the offered default, got: %s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "Created profile: fake:default") {
		t.Errorf("expected fake profile, got: %s", stdout.String())
	}
	if builtFrom.Provider != "fake" {
		t.Errorf("expected fake provider built, got %q", builtFrom.Provider)
	}
}

func TestRunSetupCommandRejectsUnknownProvider(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	setupInput = strings.NewReader("openai\n")

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `unsupported provider "openai"`) {
		t.Fatalf("expected unsupported provider error, got: %v", err)
	}
}

func TestRunSetupCommandEmptyPlainCredential(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	readPassword = func() ([]byte, error) { return []byte("tok-1234"), nil }
	setupInput = strings.NewReader("fake\n\n") // empty region

	err := runSetupCommand(&bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "Region is required") || !strings.Contains(err.Error(), "Pick a region") {
		t.Fatalf("expected region required error with help, got: %v", err)
	}
}

func TestRunProfileCreateSecondProviderWithCredentialFlags(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	var saved config.Config
	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return fakeSpec.New(nil, nil)
	}

	var stdout bytes.Buffer
	cfg := cli.ProfileCreateOpts{Provider: "fake", Name: "work", Credentials: map[string]string{"token": "tok-1234", "region": "eastus"}}
	if err := runProfileCreate(cfg, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(stdout.String(), "Profile created: fake:work") {
		t.Errorf("expected creation message, got: %q", stdout.String())
	}
	if builtFrom.Credentials["token"] != "tok-1234" || builtFrom.Credentials["region"] != "eastus" {
		t.Errorf("credentials not passed through: %+v", builtFrom.Credentials)
	}
	stored := saved.Profiles["fake:work"]
	if stored.Provider != "fake" || stored.Credentials["region"] != "eastus" {
		t.Errorf("stored profile unexpected: %+v", stored)
	}
}

func TestRunProfileCreateMissingDeclaredCredential(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()
	lookupEnv = func(string) string { return "" }

	cfg := cli.ProfileCreateOpts{Provider: "fake", Name: "work", Credentials: map[string]string{"token": "tok-1234"}}
	err := runProfileCreate(cfg, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--credential region=VALUE is required") || !strings.Contains(err.Error(), "Pick a region") {
		t.Fatalf("expected missing region error with help, got: %v", err)
	}
}

func TestRunProfileCreateCredentialsFromEnv(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()
	env := map[string]string{"TTSCLI_CRED_TOKEN": "tok-env", "TTSCLI_CRED_REGION": "eastus"}
	lookupEnv = func(key string) string { return env[key] }

	var saved config.Config
	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	saveConfig = func(cfg config.Config) error { saved = cfg; return nil }
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return fakeSpec.New(nil, nil)
	}

	var stdout bytes.Buffer
	cfg := cli.ProfileCreateOpts{Provider: "fake", Name: "work"}
	if err := runProfileCreate(cfg, &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if builtFrom.Credentials["token"] != "tok-env" || builtFrom.Credentials["region"] != "eastus" {
		t.Errorf("expected credentials from environment, got %+v", builtFrom.Credentials)
	}
	stored := saved.Profiles["fake:work"]
	if stored.Credentials["token"] != "tok-env" || stored.Credentials["region"] != "eastus" {
		t.Errorf("stored profile unexpected: %+v", stored)
	}
}

func TestRunProfileCreateFlagsWinOverEnv(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()
	env := map[string]string{"TTSCLI_CRED_TOKEN": "tok-env", "TTSCLI_CRED_REGION": "westus"}
	lookupEnv = func(key string) string { return env[key] }

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	var builtFrom config.Profile
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		builtFrom = profile
		return fakeSpec.New(nil, nil)
	}

	cfg := cli.ProfileCreateOpts{Provider: "fake", Name: "work", Credentials: map[string]string{"token": "tok-flag"}}
	if err := runProfileCreate(cfg, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if builtFrom.Credentials["token"] != "tok-flag" {
		t.Errorf("expected flag to win over environment, got %+v", builtFrom.Credentials)
	}
	if builtFrom.Credentials["region"] != "westus" {
		t.Errorf("expected region from environment, got %+v", builtFrom.Credentials)
	}
}

func TestRunProfileCreateBlankEnvCredentialStillMissing(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()
	env := map[string]string{"TTSCLI_CRED_TOKEN": "tok-env", "TTSCLI_CRED_REGION": "   "}
	lookupEnv = func(key string) string { return env[key] }

	cfg := cli.ProfileCreateOpts{Provider: "fake", Name: "work"}
	err := runProfileCreate(cfg, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "--credential region=VALUE is required") {
		t.Fatalf("expected missing region error for blank env value, got: %v", err)
	}
}

func TestRunProfileCreateAPIKeyFlagConflict(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", APIKey: "a", Credentials: map[string]string{"apiKey": "b"}}
	err := runProfileCreate(cfg, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "both as --api-key and --credential") {
		t.Fatalf("expected conflict error, got: %v", err)
	}
}

func TestRunProfileCreateAPIKeyViaCredentialFlag(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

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

	cfg := cli.ProfileCreateOpts{Provider: "gcp", Name: "work", Credentials: map[string]string{"apiKey": "via-flag"}}
	if err := runProfileCreate(cfg, &bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if builtFrom.Credentials["apiKey"] != "via-flag" {
		t.Errorf("expected apiKey from --credential, got %+v", builtFrom.Credentials)
	}
}

func TestRunProfileGetSecondProviderMasksOnlySecrets(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "fake",
			ActiveProfile:  "work",
			Profiles: map[string]config.Profile{
				"fake:work": {
					Provider:    "fake",
					Name:        "work",
					Credentials: map[string]string{"token": "tok-1234", "region": "eastus"},
					Defaults:    map[string]string{"lang": "xx-XX"},
				},
			},
		}, nil
	}

	var stdout bytes.Buffer
	if err := runProfileGet("fake:work", &stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "Token:         ****1234") {
		t.Errorf("expected masked token line, got:\n%s", out)
	}
	if !strings.Contains(out, "Region:        eastus") {
		t.Errorf("expected plain region line, got:\n%s", out)
	}
	if strings.Contains(out, "tok-1234") {
		t.Error("secret leaked into profile get output")
	}
}

func TestRunProfileListExampleUsesDefaultProviderSpec(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()
	defaultProviderName = func() string { return "fake" }

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}

	var stdout bytes.Buffer
	if err := runProfileList(&stdout); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out := stdout.String()
	// The example is built from the default provider's declared credentials,
	// not a hardcoded gcp/apiKey literal.
	want := "ttscli profile create --provider fake --name default --credential token=VALUE --credential region=VALUE"
	if !strings.Contains(out, want) {
		t.Errorf("expected spec-driven example %q, got: %s", want, out)
	}
	if strings.Contains(out, "--provider gcp") {
		t.Errorf("example must not hardcode gcp, got: %s", out)
	}
}

func TestRunDoctorCommandChecksCredentialsThroughProvider(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "fake",
			ActiveProfile:  "work",
			Profiles: map[string]config.Profile{
				"fake:work": {Provider: "fake", Name: "work", Credentials: map[string]string{"token": "t", "region": "r"}},
			},
		}, nil
	}
	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }
	checkCalled := false
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			checkCredentialsFn: func(context.Context) error {
				checkCalled = true
				return nil
			},
			listVoicesFn: func(context.Context, string) ([]tts.Voice, error) {
				t.Error("doctor must not use ListVoices for the connectivity check")
				return nil, nil
			},
		}, nil
	}

	if err := runDoctorCommand(&bytes.Buffer{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !checkCalled {
		t.Error("expected doctor to call CheckCredentials on the provider")
	}
}
