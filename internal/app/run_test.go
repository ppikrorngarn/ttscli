package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestRunParseArgsError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{}, errors.New("parse failed")
	}

	err := Run([]string{"--bad-flag"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "parse failed") {
		t.Fatalf("expected parse error passthrough, got: %v", err)
	}
}

func TestRunUsageErrorFromRealParser(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	// stubAppDeps keeps the real parseArgs: missing --text is a usage error.
	err := Run([]string{"speak"}, &bytes.Buffer{}, &bytes.Buffer{})
	var usageErr *cli.UsageError
	if !errors.As(err, &usageErr) {
		t.Fatalf("expected *cli.UsageError from the parser, got %T: %v", err, err)
	}
}

func TestRunEndToEndFlowWithRealParseArgs(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	listCalled := false
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, langCode string) ([]tts.Voice, error) {
				listCalled = true
				return []tts.Voice{{Name: "en-GB-Neural2-B"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}

	err := Run([]string{"voices", "--lang", "en-GB"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	if !listCalled {
		t.Fatal("expected provider ListVoices to be called")
	}
}

type fakeTTSClient struct {
	checkCredentialsFn func(ctx context.Context) error
	listVoicesFn       func(ctx context.Context, langCode string) ([]tts.Voice, error)
	synthesizeFn       func(ctx context.Context, req tts.SynthRequest) ([]byte, error)
}

func (f *fakeTTSClient) Name() string {
	return "gcp"
}

// CheckCredentials defaults to success so tests that only exercise synthesis
// or voice listing do not need to stub it.
func (f *fakeTTSClient) CheckCredentials(ctx context.Context) error {
	if f.checkCredentialsFn != nil {
		return f.checkCredentialsFn(ctx)
	}
	return nil
}

func (f *fakeTTSClient) ListVoices(ctx context.Context, langCode string) ([]tts.Voice, error) {
	return f.listVoicesFn(ctx, langCode)
}

func (f *fakeTTSClient) Synthesize(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
	return f.synthesizeFn(ctx, req)
}

func stubAppDeps() func() {
	oldParseArgs := parseArgs
	oldLookupEnv := lookupEnv
	oldCurrentGOOS := currentGOOS
	oldLookPathCmd := lookPathCmd
	oldNewProvider := newProvider
	oldLookupSpec := lookupSpec
	oldProviderNames := providerNames
	oldDefaultProviderName := defaultProviderName
	oldValidateProviderName := validateProviderName
	oldLoadConfig := loadConfig
	oldConfigExists := configExists
	oldSaveConfig := saveConfig
	oldGetProfile := getProfile
	oldPrintVoices := printVoices
	oldWriteFile := writeFile
	oldPlayAudio := playAudio
	oldSetupInput := setupInput
	oldNewAppCtx := newAppCtx

	loadConfig = func() (config.Config, error) {
		return config.Config{
			ActiveProvider: "gcp",
			ActiveProfile:  "default",
			Profiles: map[string]config.Profile{
				"gcp:default": {
					Provider: "gcp",
					Name:     "default",
					Credentials: map[string]string{
						"apiKey": "test-api-key",
					},
					Defaults: map[string]string{
						"lang":  "en-US",
						"voice": "en-US-Neural2-F",
					},
				},
			},
		}, nil
	}
	configExists = func() (bool, error) { return true, nil }
	// Pin the registry view to gcp only, so tests of the single-provider flows
	// (silent provider choice in setup, "Available today: gcp" errors) stay
	// independent of which real providers are compiled in. "aws" plays the
	// planned-but-unimplemented role.
	providerNames = func() []string { return []string{"gcp"} }
	defaultProviderName = func() string { return "gcp" }
	validateProviderName = func(name string) error {
		switch name {
		case "gcp":
			return nil
		case "aws":
			return fmt.Errorf("provider %q is not yet implemented. Available today: gcp", name)
		default:
			return fmt.Errorf("unsupported provider %q. Supported providers: gcp", name)
		}
	}
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, langCode string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "en-GB-Neural2-B"}}, nil
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}
	saveConfig = func(config.Config) error { return nil }
	getProfile = func(cfg config.Config, key string) (config.Profile, error) {
		if profile, ok := cfg.Profiles[key]; ok {
			return profile, nil
		}
		return config.Profile{}, fmt.Errorf("profile not found")
	}

	return func() {
		parseArgs = oldParseArgs
		lookupEnv = oldLookupEnv
		currentGOOS = oldCurrentGOOS
		lookPathCmd = oldLookPathCmd
		newProvider = oldNewProvider
		lookupSpec = oldLookupSpec
		providerNames = oldProviderNames
		defaultProviderName = oldDefaultProviderName
		validateProviderName = oldValidateProviderName
		loadConfig = oldLoadConfig
		configExists = oldConfigExists
		saveConfig = oldSaveConfig
		getProfile = oldGetProfile
		printVoices = oldPrintVoices
		writeFile = oldWriteFile
		playAudio = oldPlayAudio
		setupInput = oldSetupInput
		newAppCtx = oldNewAppCtx
	}
}

// fakeSpec is a second provider used to prove the app layer is provider-agnostic.
// It declares one secret and one plain credential.
var fakeSpec = tts.Spec{
	Name:        "fake",
	DisplayName: "Fake Speech",
	Credentials: []tts.CredentialField{
		{Key: "token", Prompt: "Enter your Fake Speech token: ", Help: "Get a token from the fake console", Secret: true},
		{Key: "region", Prompt: "Fake Speech region: ", Help: "Pick a region such as eastus"},
	},
	DefaultLang:  "xx-XX",
	DefaultVoice: "xx-XX-Fake-1",
	New: func(creds map[string]string, _ *http.Client) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(context.Context, string) ([]tts.Voice, error) {
				return []tts.Voice{{Name: "xx-XX-Fake-1"}}, nil
			},
			synthesizeFn: func(context.Context, tts.SynthRequest) ([]byte, error) {
				return []byte("audio"), nil
			},
		}, nil
	},
}

// stubFakeProvider makes the registry seams report gcp plus the fake provider.
// Call after stubAppDeps so its reset restores the real functions.
func stubFakeProvider() {
	gcpSpec, _ := tts.Lookup("gcp")
	specs := map[string]tts.Spec{"gcp": gcpSpec, "fake": fakeSpec}
	lookupSpec = func(name string) (tts.Spec, bool) {
		spec, ok := specs[name]
		return spec, ok
	}
	providerNames = func() []string { return []string{"fake", "gcp"} }
	validateProviderName = func(name string) error {
		if _, ok := specs[name]; ok {
			return nil
		}
		return tts.ValidateName(name)
	}
}
