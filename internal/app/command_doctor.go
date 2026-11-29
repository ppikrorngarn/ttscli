package app

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/player"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

// ErrChecksFailed signals that doctor printed its FAIL summary. The CLI exits
// non-zero for it without printing an additional error message.
var ErrChecksFailed = errors.New("doctor checks failed")

type doctorCheck struct {
	name   string
	ok     bool
	detail string
	hint   string
}

func runDoctorCommand(stdout io.Writer) error {
	checks := collectDoctorChecks()
	checks = append(checks, checkPlaybackCapability(currentGOOS(), lookPathCmd))

	failed := printDoctorChecks(stdout, checks)
	if failed > 0 {
		fmt.Fprintf(stdout, "\n✗ Doctor result: FAIL (%d check(s) failed)\n", failed)
		return ErrChecksFailed
	}

	fmt.Fprintln(stdout, "\n✓ Doctor result: OK - All checks passed")
	return nil
}

// collectDoctorChecks runs the configuration checks in order and stops at the
// first failure, reporting API connectivity as skipped rather than running it
// against an unusable configuration.
func collectDoctorChecks() []doctorCheck {
	cfg, check, ok := checkConfig()
	checks := []doctorCheck{check}
	if !ok {
		return append(checks, skippedCheck("configuration unavailable", "Fix the config file first to test API connectivity."))
	}

	check, ok = checkProfiles(cfg)
	checks = append(checks, check)
	if !ok {
		return append(checks, skippedCheck("no profiles configured", "Create a profile first to test API connectivity."))
	}

	profile, check, ok := checkActiveProfile(cfg)
	checks = append(checks, check)
	if !ok {
		if cfg.ActiveProvider == "" || cfg.ActiveProfile == "" {
			return append(checks, skippedCheck("no active profile", "Set an active profile first to test API connectivity."))
		}
		return append(checks, skippedCheck("invalid active profile", "Fix or change the active profile first."))
	}

	provider, check, ok := checkProvider(profile)
	checks = append(checks, check)
	if !ok {
		return append(checks, skippedCheck("provider initialization failed", "Fix provider initialization errors first."))
	}

	check, _ = checkConnectivity(provider)
	return append(checks, check)
}

// checkConfig loads the configuration and distinguishes a missing file from a
// readable one. LoadConfig returns an empty config when no file exists, so the
// file is probed separately instead of reporting an empty config as readable.
func checkConfig() (config.Config, doctorCheck, bool) {
	cfg, err := loadConfig()
	if err == nil {
		var exists bool
		exists, err = configExists()
		if err == nil && !exists {
			return cfg, doctorCheck{
				name:   "Config file",
				detail: "No configuration file yet",
				hint:   "Run \"ttscli setup\" to create one.",
			}, false
		}
	}
	if err != nil {
		return cfg, doctorCheck{
			name:   "Config file",
			detail: err.Error(),
			hint:   "Check that the config file exists and has proper read permissions.",
		}, false
	}
	return cfg, doctorCheck{
		name:   "Config file",
		ok:     true,
		detail: "Configuration file found and readable",
	}, true
}

func checkProfiles(cfg config.Config) (doctorCheck, bool) {
	if len(cfg.Profiles) == 0 {
		return doctorCheck{
			name:   "Profiles",
			detail: "No profiles configured",
			hint:   "Run \"ttscli setup\" for interactive setup or \"ttscli profile create\" to add a profile.",
		}, false
	}
	return doctorCheck{
		name:   "Profiles",
		ok:     true,
		detail: fmt.Sprintf("%d profile(s) configured", len(cfg.Profiles)),
	}, true
}

func checkActiveProfile(cfg config.Config) (config.Profile, doctorCheck, bool) {
	if cfg.ActiveProvider == "" || cfg.ActiveProfile == "" {
		return config.Profile{}, doctorCheck{
			name:   "Active profile",
			detail: "No active profile set",
			hint:   "Use \"ttscli profile use <provider:name>\" to select an active profile.",
		}, false
	}
	activeProfileKey := cfg.ActiveKey()
	profile, err := getProfile(cfg, activeProfileKey)
	if err != nil {
		return config.Profile{}, doctorCheck{
			name:   "Active profile",
			detail: err.Error(),
			hint:   "Use \"ttscli profile use <provider:name>\" to select a valid profile.",
		}, false
	}
	return profile, doctorCheck{
		name:   "Active profile",
		ok:     true,
		detail: fmt.Sprintf("%s (provider: %s)", activeProfileKey, profile.Provider),
	}, true
}

func checkProvider(profile config.Profile) (tts.Provider, doctorCheck, bool) {
	provider, err := newProvider(profile)
	if err != nil {
		return nil, doctorCheck{
			name:   "Provider initialization",
			detail: err.Error(),
			hint:   "Check the profile credentials and configuration.",
		}, false
	}
	return provider, doctorCheck{
		name:   "Provider initialization",
		ok:     true,
		detail: fmt.Sprintf("%s provider initialized", provider.Name()),
	}, true
}

func checkConnectivity(provider tts.Provider) (doctorCheck, bool) {
	ctx, stop := newAppCtx()
	defer stop()

	if err := provider.CheckCredentials(ctx); err != nil {
		return doctorCheck{
			name:   "API connectivity",
			detail: err.Error(),
			hint:   "Verify your API key, permissions, and that the TTS service is enabled.",
		}, false
	}
	return doctorCheck{
		name:   "API connectivity",
		ok:     true,
		detail: fmt.Sprintf("Credentials accepted by the %s API", provider.Name()),
	}, true
}

// skippedCheck reports API connectivity as skipped because an earlier check
// failed. reason and hint explain what to fix first.
func skippedCheck(reason, hint string) doctorCheck {
	return doctorCheck{
		name:   "API connectivity",
		detail: "Skipped (" + reason + ")",
		hint:   hint,
	}
}

func checkPlaybackCapability(goos string, lookPath func(file string) (string, error)) doctorCheck {
	name, _, err := player.Detect(goos, lookPath)
	if err != nil {
		return doctorCheck{
			name:   "Audio playback",
			detail: err.Error(),
			hint:   playbackHint(goos),
		}
	}
	return doctorCheck{name: "Audio playback", ok: true, detail: name + " found"}
}

func playbackHint(goos string) string {
	switch goos {
	case "darwin":
		return "macOS should include afplay by default. Check your system installation."
	case "linux":
		return "Install a player: sudo apt install mpg123 (Debian/Ubuntu) or sudo dnf install mpg123 (Fedora)"
	case "windows":
		return "Install ffplay (ships with ffmpeg from https://ffmpeg.org/) or mpg123, and ensure the binary is on your PATH."
	default:
		return "Audio playback is supported on macOS, Linux, and Windows."
	}
}

func printDoctorChecks(stdout io.Writer, checks []doctorCheck) int {
	fmt.Fprintln(stdout, "Running diagnostics...")
	fmt.Fprintln(stdout)
	failed := 0
	for _, check := range checks {
		if !check.ok {
			failed++
		}
		status := "✓"
		if !check.ok {
			status = "✗"
		}
		fmt.Fprintf(stdout, "  [%s] %s: %s\n", status, check.name, check.detail)
		if !check.ok && strings.TrimSpace(check.hint) != "" {
			fmt.Fprintf(stdout, "       → %s\n", check.hint)
		}
	}
	return failed
}
