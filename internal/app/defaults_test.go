package app

import (
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestMaskAPIKey(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"", "(not set)"},
		{"   ", "(not set)"},
		{"abc", "****"},
		{"abcd", "****"},
		{"abcde", "****bcde"},
		{"AIzaSyABC123", "****C123"},
	}
	for _, tt := range tests {
		got := maskSecret(tt.input)
		if got != tt.want {
			t.Errorf("maskSecret(%q) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestCredentialString(t *testing.T) {
	p := config.Profile{Credentials: map[string]string{"apiKey": "  mykey  "}}
	if got := credentialString(p, "apiKey"); got != "mykey" {
		t.Errorf("expected mykey, got %q", got)
	}
	if got := credentialString(config.Profile{}, "apiKey"); got != "" {
		t.Errorf("expected empty string for nil credentials, got %q", got)
	}
}

func TestCredentialLabel(t *testing.T) {
	// credentialLabel is the generic camelCase fallback; it no longer special
	// cases "apiKey". Providers that need "API Key" set CredentialField.Label.
	for key, want := range map[string]string{
		"apiKey":          "Api Key",
		"region":          "Region",
		"subscriptionKey": "Subscription Key",
		"token":           "Token",
	} {
		if got := credentialLabel(key); got != want {
			t.Errorf("credentialLabel(%q) = %q, want %q", key, got, want)
		}
	}
}

func TestCredentialFieldLabel(t *testing.T) {
	// A declared Label wins over the generic derivation from Key.
	if got := credentialFieldLabel(tts.CredentialField{Key: "apiKey", Label: "API Key"}); got != "API Key" {
		t.Errorf("expected declared Label to win, got %q", got)
	}
	// Without a Label (or with a blank one) the key is derived generically.
	if got := credentialFieldLabel(tts.CredentialField{Key: "region"}); got != "Region" {
		t.Errorf("expected generic fallback, got %q", got)
	}
	if got := credentialFieldLabel(tts.CredentialField{Key: "subscriptionKey", Label: "   "}); got != "Subscription Key" {
		t.Errorf("expected blank Label to fall back, got %q", got)
	}
}

func TestCredentialLinesKnownProviderMasksSecrets(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	p := config.Profile{Provider: "gcp", Credentials: map[string]string{"apiKey": "secret-1234"}}
	lines := credentialLines(p)
	if len(lines) != 1 || lines[0].label != "API Key" || lines[0].value != "****1234" {
		t.Fatalf("unexpected lines: %+v", lines)
	}
}

func TestCredentialLinesSecretAndPlainFields(t *testing.T) {
	reset := stubAppDeps()
	defer reset()
	stubFakeProvider()

	p := config.Profile{Provider: "fake", Credentials: map[string]string{"token": "tok-9999", "region": "eastus"}}
	lines := credentialLines(p)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %+v", lines)
	}
	if lines[0].label != "Token" || lines[0].value != "****9999" {
		t.Errorf("secret field not masked: %+v", lines[0])
	}
	if lines[1].label != "Region" || lines[1].value != "eastus" {
		t.Errorf("plain field should be shown: %+v", lines[1])
	}

	missing := credentialLines(config.Profile{Provider: "fake", Credentials: map[string]string{"token": "tok-9999"}})
	if missing[1].value != "(not set)" {
		t.Errorf("missing plain field should read (not set), got %+v", missing[1])
	}
}

func TestCredentialLinesUnknownProviderMasksEverything(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	p := config.Profile{Provider: "mystery", Credentials: map[string]string{"zeta": "zz-1111", "alpha": "aa-2222"}}
	lines := credentialLines(p)
	if len(lines) != 2 || lines[0].label != "Alpha" || lines[0].value != "****2222" || lines[1].label != "Zeta" || lines[1].value != "****1111" {
		t.Fatalf("expected sorted, fully masked lines, got %+v", lines)
	}
}

func TestResolveProfileDefaults(t *testing.T) {
	profile := config.Profile{
		Defaults: map[string]string{
			"voice": "en-US-Neural2-F",
			"lang":  "en-US",
		},
	}

	// Neither flag set — profile defaults applied.
	cfg := resolveProfileDefaults(cli.SpeechOpts{}, profile, tts.Spec{})
	if cfg.Voice != "en-US-Neural2-F" || cfg.Lang != "en-US" {
		t.Errorf("expected profile defaults, got voice=%q lang=%q", cfg.Voice, cfg.Lang)
	}

	// Voice flag set — voice kept, lang from profile.
	cfg2 := resolveProfileDefaults(cli.SpeechOpts{Voice: "custom", HasVoiceFlag: true}, profile, tts.Spec{})
	if cfg2.Voice != "custom" {
		t.Errorf("expected custom voice to be kept, got %q", cfg2.Voice)
	}
	if cfg2.Lang != "en-US" {
		t.Errorf("expected lang from profile, got %q", cfg2.Lang)
	}

	// Lang flag set to another language — lang kept, and the profile's en-US
	// voice must not be applied to an en-GB request.
	cfg3 := resolveProfileDefaults(cli.SpeechOpts{Lang: "en-GB", HasLangFlag: true}, profile, tts.Spec{})
	if cfg3.Lang != "en-GB" {
		t.Errorf("expected en-GB to be kept, got %q", cfg3.Lang)
	}
	if cfg3.Voice != "" {
		t.Errorf("expected profile voice to be skipped for a different language, got %q", cfg3.Voice)
	}

	// Lang flag set to the profile's own language — profile voice still applies.
	cfg3b := resolveProfileDefaults(cli.SpeechOpts{Lang: "en-us", HasLangFlag: true}, profile, tts.Spec{})
	if cfg3b.Voice != "en-US-Neural2-F" {
		t.Errorf("expected profile voice for matching language (case-insensitive), got %q", cfg3b.Voice)
	}

	// Profile with a voice but no language: voice applies to any request.
	voiceOnly := config.Profile{Defaults: map[string]string{"voice": "any-voice"}}
	cfg3c := resolveProfileDefaults(cli.SpeechOpts{Lang: "fr-FR", HasLangFlag: true}, voiceOnly, tts.Spec{})
	if cfg3c.Voice != "any-voice" {
		t.Errorf("expected voice-only profile default to apply, got %q", cfg3c.Voice)
	}

	// Both flags set — both kept.
	cfg4 := resolveProfileDefaults(cli.SpeechOpts{Voice: "custom", Lang: "fr-FR", HasVoiceFlag: true, HasLangFlag: true}, profile, tts.Spec{})
	if cfg4.Voice != "custom" || cfg4.Lang != "fr-FR" {
		t.Errorf("expected flags to take precedence, got voice=%q lang=%q", cfg4.Voice, cfg4.Lang)
	}
}

func TestResolveProfileDefaultsEmptyProfileDefaults(t *testing.T) {
	profile := config.Profile{Defaults: map[string]string{}}
	cfg := resolveProfileDefaults(cli.SpeechOpts{Voice: "v", Lang: "l"}, profile, tts.Spec{})
	if cfg.Voice != "v" || cfg.Lang != "l" {
		t.Errorf("expected original values kept when profile has no defaults, got voice=%q lang=%q", cfg.Voice, cfg.Lang)
	}
}

func TestResolveProfileDefaultsFallsBackToSpecVoice(t *testing.T) {
	spec := tts.Spec{DefaultLang: "en-US", DefaultVoice: "en-US-Neural2-F"}
	profile := config.Profile{Defaults: map[string]string{"lang": "en-US"}}

	// No voice anywhere: spec default for the resolved language.
	cfg := resolveProfileDefaults(cli.SpeechOpts{Lang: "en-US"}, profile, spec)
	if cfg.Voice != "en-US-Neural2-F" {
		t.Errorf("expected spec default voice, got %q", cfg.Voice)
	}

	// Spec has no default for the language: voice stays empty so the
	// provider API can pick one.
	cfg2 := resolveProfileDefaults(cli.SpeechOpts{Lang: "fr-FR", HasLangFlag: true}, profile, spec)
	if cfg2.Voice != "" {
		t.Errorf("expected empty voice for fr-FR, got %q", cfg2.Voice)
	}

	// Profile voice wins over the spec default.
	withVoice := config.Profile{Defaults: map[string]string{"lang": "en-US", "voice": "en-US-Chirp3-HD-Kore"}}
	cfg3 := resolveProfileDefaults(cli.SpeechOpts{Lang: "en-US"}, withVoice, spec)
	if cfg3.Voice != "en-US-Chirp3-HD-Kore" {
		t.Errorf("expected profile voice to win, got %q", cfg3.Voice)
	}

	// Explicit flag wins over everything.
	cfg4 := resolveProfileDefaults(cli.SpeechOpts{Lang: "en-US", Voice: "custom", HasVoiceFlag: true}, withVoice, spec)
	if cfg4.Voice != "custom" {
		t.Errorf("expected flag voice to win, got %q", cfg4.Voice)
	}

	// A zero Spec (provider unknown to the registry) adds no voice.
	cfg5 := resolveProfileDefaults(cli.SpeechOpts{Lang: "en-US"}, profile, tts.Spec{})
	if cfg5.Voice != "" {
		t.Errorf("expected empty voice for a zero spec, got %q", cfg5.Voice)
	}
}
