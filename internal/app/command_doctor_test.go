package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func TestCheckPlaybackCapabilityDarwinFound(t *testing.T) {
	check := checkPlaybackCapability("darwin", func(f string) (string, error) {
		return "/usr/bin/" + f, nil
	})
	if !check.ok || check.detail != "afplay found" {
		t.Errorf("expected ok with afplay, got %+v", check)
	}
}

func TestCheckPlaybackCapabilityDarwinNotFound(t *testing.T) {
	check := checkPlaybackCapability("darwin", func(f string) (string, error) {
		return "", errors.New("not found")
	})
	if check.ok {
		t.Error("expected not ok")
	}
	if !strings.Contains(check.detail, "afplay") {
		t.Errorf("expected detail to mention afplay, got %q", check.detail)
	}
}

func TestCheckPlaybackCapabilityLinuxPrefersMpg123(t *testing.T) {
	check := checkPlaybackCapability("linux", func(f string) (string, error) {
		if f == "mpg123" {
			return "/usr/bin/mpg123", nil
		}
		return "", errors.New("missing")
	})
	if !check.ok || check.detail != "mpg123 found" {
		t.Errorf("expected ok with mpg123, got %+v", check)
	}
}

func TestCheckPlaybackCapabilityLinuxFallbackPaplay(t *testing.T) {
	check := checkPlaybackCapability("linux", func(f string) (string, error) {
		if f == "paplay" {
			return "/usr/bin/paplay", nil
		}
		return "", errors.New("missing")
	})
	if !check.ok || check.detail != "paplay found" {
		t.Errorf("expected ok with paplay, got %+v", check)
	}
}

func TestCheckPlaybackCapabilityLinuxFallbackFfplay(t *testing.T) {
	check := checkPlaybackCapability("linux", func(f string) (string, error) {
		if f == "ffplay" {
			return "/usr/bin/ffplay", nil
		}
		return "", errors.New("missing")
	})
	if !check.ok || check.detail != "ffplay found" {
		t.Errorf("expected ok with ffplay, got %+v", check)
	}
}

func TestCheckPlaybackCapabilityLinuxNoPlayers(t *testing.T) {
	check := checkPlaybackCapability("linux", func(f string) (string, error) {
		return "", errors.New("missing")
	})
	if check.ok {
		t.Error("expected not ok when no players found")
	}
}

func TestCheckPlaybackCapabilityWindowsFound(t *testing.T) {
	check := checkPlaybackCapability("windows", func(f string) (string, error) {
		if f == "mpg123" {
			return `C:\tools\mpg123.exe`, nil
		}
		return "", errors.New("missing")
	})
	if !check.ok || check.detail != "mpg123 found" {
		t.Errorf("expected ok with mpg123, got %+v", check)
	}
}

func TestCheckPlaybackCapabilityWindowsFfplay(t *testing.T) {
	check := checkPlaybackCapability("windows", func(f string) (string, error) {
		if f == "ffplay" {
			return `C:\tools\ffplay.exe`, nil
		}
		return "", errors.New("missing")
	})
	if !check.ok || check.detail != "ffplay found" {
		t.Errorf("expected ok with ffplay, got %+v", check)
	}
}

func TestCheckPlaybackCapabilityWindowsNotFound(t *testing.T) {
	check := checkPlaybackCapability("windows", func(f string) (string, error) {
		return "", errors.New("missing")
	})
	if check.ok {
		t.Error("expected not ok when no players found")
	}
}

func TestCheckPlaybackCapabilityUnsupportedPlatform(t *testing.T) {
	check := checkPlaybackCapability("plan9", func(f string) (string, error) {
		return "", nil
	})
	if check.ok {
		t.Error("expected not ok for unsupported platform")
	}
	if !strings.Contains(check.detail, "plan9") {
		t.Errorf("expected platform name in detail, got %q", check.detail)
	}
}

func TestPrintDoctorChecksAllPass(t *testing.T) {
	var stdout bytes.Buffer
	checks := []doctorCheck{
		{name: "A", ok: true, detail: "fine"},
		{name: "B", ok: true, detail: "also fine"},
	}
	failed := printDoctorChecks(&stdout, checks)
	if failed != 0 {
		t.Errorf("expected 0 failed, got %d", failed)
	}
	if strings.Contains(stdout.String(), "✗") {
		t.Error("expected no ✗ in output")
	}
	if !strings.Contains(stdout.String(), "✓") {
		t.Error("expected ✓ in output")
	}
}

func TestPrintDoctorChecksSomeFail(t *testing.T) {
	var stdout bytes.Buffer
	checks := []doctorCheck{
		{name: "A", ok: true, detail: "fine"},
		{name: "B", ok: false, detail: "broken", hint: "fix it"},
	}
	failed := printDoctorChecks(&stdout, checks)
	if failed != 1 {
		t.Errorf("expected 1 failed, got %d", failed)
	}
	out := stdout.String()
	if !strings.Contains(out, "✗") {
		t.Error("expected ✗ in output")
	}
	if !strings.Contains(out, "✓") {
		t.Error("expected ✓ in output")
	}
	if !strings.Contains(out, "fix it") {
		t.Error("expected hint in output")
	}
}

func TestPrintDoctorChecksHintOnlyOnFail(t *testing.T) {
	var stdout bytes.Buffer
	checks := []doctorCheck{
		{name: "A", ok: true, detail: "fine", hint: "should not appear"},
	}
	printDoctorChecks(&stdout, checks)
	if strings.Contains(stdout.String(), "should not appear") {
		t.Error("expected hint not to appear for passing check")
	}
}

func TestRunDoctorCommandOK(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }

	var stdout bytes.Buffer
	if err := runDoctorCommand(&stdout); err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if !strings.Contains(stdout.String(), "Doctor result: OK") {
		t.Errorf("expected OK result, got: %q", stdout.String())
	}
}

func TestRunDoctorCommandNoProfiles(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{Profiles: map[string]config.Profile{}}, nil
	}
	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }

	var stdout bytes.Buffer
	err := runDoctorCommand(&stdout)
	if err == nil {
		t.Fatal("expected error when no profiles configured")
	}
	out := stdout.String()
	if !strings.Contains(out, "✗") {
		t.Errorf("expected ✗ in result, got: %q", out)
	}
	if !strings.Contains(out, "no profiles configured") {
		t.Errorf("expected no profiles message, got: %q", out)
	}
}

func TestRunDoctorCommandAPIConnectivityFail(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			checkCredentialsFn: func(ctx context.Context) error {
				return errors.New("API error")
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}

	var stdout bytes.Buffer
	err := runDoctorCommand(&stdout)
	if err == nil {
		t.Fatal("expected error when API fails")
	}
	if !strings.Contains(stdout.String(), "✗") || !strings.Contains(stdout.String(), "API connectivity") {
		t.Errorf("expected API connectivity failure, got: %q", stdout.String())
	}
	if !strings.Contains(stdout.String(), "API error") {
		t.Errorf("expected credential error detail in output, got: %q", stdout.String())
	}
}

func TestRunDoctorCommandNoActiveProfile(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	loadConfig = func() (config.Config, error) {
		return config.Config{
			Profiles: map[string]config.Profile{
				"gcp:default": {Provider: "gcp", Name: "default"},
			},
		}, nil
	}
	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }

	var stdout bytes.Buffer
	err := runDoctorCommand(&stdout)
	if err == nil {
		t.Fatal("expected error when no active profile set")
	}
	if !strings.Contains(stdout.String(), "No active profile set") {
		t.Errorf("expected no active profile message, got: %q", stdout.String())
	}
}

func TestRunDoctorCommandGetProfileError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }
	getProfile = func(cfg config.Config, key string) (config.Profile, error) {
		return config.Profile{}, errors.New("profile lookup failed")
	}

	var stdout bytes.Buffer
	err := runDoctorCommand(&stdout)
	if err == nil {
		t.Fatal("expected error when getProfile fails")
	}
	out := stdout.String()
	if !strings.Contains(out, "profile lookup failed") {
		t.Errorf("expected getProfile error detail in output, got: %q", out)
	}
	if !strings.Contains(out, "Skipped (invalid active profile)") {
		t.Errorf("expected API connectivity to be skipped, got: %q", out)
	}
}

func TestRunDoctorCommandNewProviderError(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return nil, errors.New("provider init failed")
	}

	var stdout bytes.Buffer
	err := runDoctorCommand(&stdout)
	if err == nil {
		t.Fatal("expected error when newProvider fails")
	}
	out := stdout.String()
	if !strings.Contains(out, "Provider initialization") {
		t.Errorf("expected Provider initialization check in output, got: %q", out)
	}
	if !strings.Contains(out, "provider init failed") {
		t.Errorf("expected newProvider error detail in output, got: %q", out)
	}
	if !strings.Contains(out, "Skipped (provider initialization failed)") {
		t.Errorf("expected API connectivity to be skipped, got: %q", out)
	}
}

func TestRunDoctorCommandDoesNotListVoices(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	currentGOOS = func() string { return "darwin" }
	lookPathCmd = func(f string) (string, error) { return "/usr/bin/" + f, nil }
	// The connectivity check must go through CheckCredentials, not ListVoices:
	// a provider with a static or failing voice list (alibaba) still reports
	// the truth about the credentials.
	newProvider = func(profile config.Profile) (tts.Provider, error) {
		return &fakeTTSClient{
			listVoicesFn: func(ctx context.Context, lang string) ([]tts.Voice, error) {
				t.Error("doctor must not use ListVoices for the connectivity check")
				return nil, errors.New("voices unavailable")
			},
			synthesizeFn: func(ctx context.Context, req tts.SynthRequest) ([]byte, error) {
				return nil, nil
			},
		}, nil
	}

	var stdout bytes.Buffer
	if err := runDoctorCommand(&stdout); err != nil {
		t.Fatalf("expected doctor to pass on CheckCredentials alone, got: %v", err)
	}
	if !strings.Contains(stdout.String(), "Credentials accepted by the gcp API") {
		t.Errorf("expected credential-check success detail, got: %q", stdout.String())
	}
}
