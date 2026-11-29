package app

import (
	"fmt"
	"io"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

// Run is the public entry point for the CLI.
func Run(args []string, stdout, stderr io.Writer) error {
	cmd, err := parseArgs(args, stdout, stderr)
	if err != nil {
		return err
	}

	switch cmd.Mode {
	case cli.ModeSetup:
		return runSetupCommand(stdout, stderr)
	case cli.ModeDoctor:
		return runDoctorCommand(stdout)
	case cli.ModeCompletion:
		return runCompletionCommand(cmd.Completion, stdout)
	case cli.ModeProfile:
		return runProfileCommand(cmd.Profile, stdout)
	case cli.ModeSpeak, cli.ModeSave, cli.ModeVoices:
		// Continue with synth/list flow below.
	default:
		return &cli.UsageError{Err: fmt.Errorf("unsupported mode: %s", cmd.Mode)}
	}

	// Load profile-based config
	appCfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// Determine which profile to use
	profileKey, err := resolveProfileKey(cmd, appCfg)
	if err != nil {
		return err
	}

	// Get the profile
	profile, err := getProfile(appCfg, profileKey)
	if err != nil {
		return fmt.Errorf("get profile %q: %w", profileKey, err)
	}

	// Create provider
	provider, err := newProvider(profile)
	if err != nil {
		return fmt.Errorf("create provider: %w", err)
	}

	spec, _ := lookupSpec(profile.Provider)

	// Execute with provider
	switch cmd.Mode {
	case cli.ModeVoices:
		lang := cmd.Voices.Lang
		if !cmd.Voices.HasLangFlag && profile.Defaults["lang"] != "" {
			lang = profile.Defaults["lang"]
		}
		return runVoicesWithProvider(provider, lang, stdout)
	case cli.ModeSave:
		opts := resolveProfileDefaults(cmd.Save.SpeechOpts, profile, spec)
		return runSynthWithProvider(opts, cmd.Save.Out, false, provider, stdout, stderr)
	default: // cli.ModeSpeak
		opts := resolveProfileDefaults(cmd.Speech, profile, spec)
		return runSynthWithProvider(opts, "", true, provider, stdout, stderr)
	}
}

// resolveProfileKey picks the profile key from the command's --profile flag, or
// falls back to the active profile in config.
func resolveProfileKey(cmd cli.Command, appCfg config.Config) (string, error) {
	var profileFlag string
	switch cmd.Mode {
	case cli.ModeVoices:
		profileFlag = cmd.Voices.Profile
	case cli.ModeSave:
		profileFlag = cmd.Save.Profile
	default:
		profileFlag = cmd.Speech.Profile
	}

	if profileFlag != "" {
		key, _, _, err := config.ParseProfileKey(profileFlag)
		if err != nil {
			// An invalid --profile value is a usage error, not a runtime failure.
			return "", &cli.UsageError{Err: err}
		}
		return key, nil
	}
	key := appCfg.ActiveKey()
	if key == "" {
		return "", fmt.Errorf("no active profile set. Run 'ttscli profile use <provider:name>' or use --profile flag")
	}
	return key, nil
}

func runVoicesWithProvider(provider tts.Provider, lang string, stdout io.Writer) error {
	ctx, stop := newAppCtx()
	defer stop()

	voices, err := provider.ListVoices(ctx, lang)
	if err != nil {
		return fmt.Errorf("list voices: %w", err)
	}
	printVoices(stdout, lang, voices)
	return nil
}

func runSynthWithProvider(opts cli.SpeechOpts, out string, play bool, provider tts.Provider, stdout, stderr io.Writer) error {
	ctx, stop := newAppCtx()
	defer stop()

	fmt.Fprintln(stdout, "Synthesizing speech...")
	req := tts.SynthRequest{
		Text:         opts.Text,
		LanguageCode: opts.Lang,
		VoiceName:    opts.Voice,
	}
	audioBytes, err := provider.Synthesize(ctx, req)
	if err != nil {
		return fmt.Errorf("synthesize speech: %w", err)
	}

	if out != "" {
		if err := writeFile(out, audioBytes, 0o644); err != nil {
			return fmt.Errorf("save audio file: %w", err)
		}
		fmt.Fprintf(stdout, "✓ Saved audio to: %s\n", out)
	}

	if play {
		fmt.Fprintln(stdout, "Playing audio...")
		if err := playAudio(ctx, audioBytes, stdout, stderr); err != nil {
			return fmt.Errorf("play audio: %w", err)
		}
		fmt.Fprintln(stdout, "Playback complete.")
	}

	return nil
}
