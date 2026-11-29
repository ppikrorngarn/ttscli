package app

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

func runProfileCommand(cfg cli.Config, stdout io.Writer) error {
	switch cfg.DefaultSubcommand {
	case cli.ProfileList:
		return runProfileList(stdout)
	case cli.ProfileCreate:
		return runProfileCreate(cfg, stdout)
	case cli.ProfileDelete:
		return runProfileDelete(cfg, stdout)
	case cli.ProfileUse:
		return runProfileUse(cfg, stdout)
	case cli.ProfileGet:
		return runProfileGet(cfg, stdout)
	case cli.ProfileSet:
		return runProfileSet(cfg, stdout)
	default:
		return fmt.Errorf("unsupported profile subcommand: %s", cfg.DefaultSubcommand)
	}
}

func runProfileList(stdout io.Writer) error {
	appCfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if len(appCfg.Profiles) == 0 {
		fmt.Fprintln(stdout, "No profiles configured yet.")
		fmt.Fprintln(stdout)
		fmt.Fprintln(stdout, "Create your first profile with one of these commands:")
		fmt.Fprintln(stdout, "  ttscli setup                              # Interactive setup wizard")
		fmt.Fprintln(stdout, "  "+profileCreateExample())
		return nil
	}

	fmt.Fprintln(stdout, "Configured profiles:")
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "PROFILE KEY      PROVIDER   NAME       DEFAULT VOICE        LANG")
	fmt.Fprintln(stdout, "──────────────── ───────── ───────── ───────────────────── ────────")
	keys := make([]string, 0, len(appCfg.Profiles))
	for key := range appCfg.Profiles {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		profile := appCfg.Profiles[key]
		isActive := ""
		if appCfg.IsActive(profile) {
			isActive = " ✓"
		}
		defaultVoice := profile.Defaults["voice"]
		if defaultVoice == "" {
			defaultVoice = "(not set)"
		}
		defaultLang := profile.Defaults["lang"]
		if defaultLang == "" {
			defaultLang = "(not set)"
		}
		fmt.Fprintf(stdout, "%-16s %-9s %-9s %-21s %-8s%s\n",
			key, profile.Provider, profile.Name, defaultVoice, defaultLang, isActive)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Legend: ✓ = active profile")
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Manage profiles:")
	fmt.Fprintln(stdout, "  ttscli profile create --provider <provider> --name <name> --api-key <key>")
	fmt.Fprintln(stdout, "  ttscli profile create --provider <provider> --name <name> -c <key>=<value> ...")
	fmt.Fprintln(stdout, "  ttscli profile use <provider:name>")
	fmt.Fprintln(stdout, "  ttscli profile get <provider:name>")
	fmt.Fprintln(stdout, "  ttscli profile delete <provider:name>")
	return nil
}

// profileCreateExample renders a concrete "profile create" command for the
// default provider using the credential keys its Spec declares, so the app
// layer needs no provider name or credential key literal.
func profileCreateExample() string {
	name := defaultProviderName()
	if name == "" {
		name = "<provider>"
	}
	cmd := fmt.Sprintf("ttscli profile create --provider %s --name default", name)
	if spec, ok := lookupSpec(name); ok {
		for _, field := range spec.Credentials {
			cmd += fmt.Sprintf(" --credential %s=VALUE", field.Key)
		}
	}
	return cmd
}

func runProfileCreate(cfg cli.Config, stdout io.Writer) error {
	if strings.TrimSpace(cfg.Provider) == "" {
		return fmt.Errorf("--provider is required. Available providers: %s", strings.Join(providerNames(), ", "))
	}
	if strings.TrimSpace(cfg.ProfileName) == "" {
		return fmt.Errorf("--name is required. Choose a unique name for this profile")
	}

	normalizedProvider := strings.ToLower(strings.TrimSpace(cfg.Provider))

	_, providerName, profileName, err := config.BuildProfileKey(normalizedProvider, cfg.ProfileName)
	if err != nil {
		return err
	}
	if err := validateProviderName(providerName); err != nil {
		return err
	}
	spec, ok := lookupSpec(providerName)
	if !ok {
		return fmt.Errorf("provider %q is registered but has no spec", providerName)
	}

	creds, err := collectCreateCredentials(cfg, spec)
	if err != nil {
		return err
	}

	defaults := make(map[string]string)
	if cfg.DefaultVoice != "" {
		defaults["voice"] = cfg.DefaultVoice
	}

	fmt.Fprintln(stdout, "Validating provider credentials...")

	profileKey, _, isActive, err := createProfile(spec, profileName, creds, defaults)
	if err != nil {
		return err
	}

	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "✓ Profile created: %s\n", profileKey)
	if isActive {
		fmt.Fprintf(stdout, "✓ Profile set as active.\n")
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Usage:")
	fmt.Fprintf(stdout, "  ttscli speak --text \"Hello\" --profile %s\n", profileKey)
	fmt.Fprintf(stdout, "  ttscli profile use %s\n", profileKey)
	return nil
}

// createProfile is the single creation path shared by setup and profile
// create. It validates the profile key, checks the credentials against the
// provider, requires a requested default voice to exist for the validation
// language, stores the profile (making it active when none is set) and saves
// the config. It returns the stored key, the profile, and whether the profile
// is the active one.
func createProfile(spec tts.Spec, name string, creds map[string]string, defaults map[string]string) (string, config.Profile, bool, error) {
	profileKey, providerName, profileName, err := config.BuildProfileKey(spec.Name, name)
	if err != nil {
		return "", config.Profile{}, false, err
	}

	profile := config.Profile{
		Provider:    providerName,
		Name:        profileName,
		Credentials: creds,
		Defaults:    defaults,
	}

	appCfg, err := loadConfig()
	if err != nil {
		return "", config.Profile{}, false, fmt.Errorf("load config: %w", err)
	}
	if _, err := appCfg.Lookup(profileKey); err == nil {
		return "", config.Profile{}, false, fmt.Errorf("profile %q already exists. Choose a different name or delete it first", profileKey)
	}

	provider, err := newProvider(profile)
	if err != nil {
		return "", config.Profile{}, false, fmt.Errorf("create provider: %w", err)
	}

	ctx, stop := newAppCtx()
	defer stop()

	if err := provider.CheckCredentials(ctx); err != nil {
		return "", config.Profile{}, false, fmt.Errorf("validate provider: %w", err)
	}

	// A requested default voice must exist for the language it will be used with.
	if voice := defaults["voice"]; voice != "" {
		checkLang := defaults["lang"]
		if checkLang == "" {
			checkLang = spec.DefaultLang
		}
		voices, err := provider.ListVoices(ctx, checkLang)
		if err != nil {
			return "", config.Profile{}, false, fmt.Errorf("list voices: %w", err)
		}
		if !voiceExists(voice, voices) {
			return "", config.Profile{}, false, fmt.Errorf("voice '%s' is not available for language '%s'. Run 'ttscli voices --lang %s' to see available voices", voice, checkLang, checkLang)
		}
	}

	if _, err := appCfg.AddProfile(profile); err != nil {
		return "", config.Profile{}, false, err
	}
	if err := saveConfig(appCfg); err != nil {
		return "", config.Profile{}, false, fmt.Errorf("save config: %w", err)
	}
	return profileKey, profile, appCfg.IsActive(profile), nil
}

// collectCreateCredentials merges --api-key and --credential flags and checks
// that every field the provider declares is present. Undeclared keys are kept
// so a profile can carry provider-specific extras, but declared ones win.
// A declared field not given by flag falls back to TTSCLI_CRED_<KEY> in the
// environment, so secrets need not appear in shell history or the process
// list. Flags win over the environment.
func collectCreateCredentials(cfg cli.Config, spec tts.Spec) (map[string]string, error) {
	creds := make(map[string]string, len(cfg.Credentials)+1)
	for key, value := range cfg.Credentials {
		creds[key] = value
	}
	if cfg.APIKey != "" {
		if _, dup := creds["apiKey"]; dup {
			return nil, fmt.Errorf("apiKey was given both as --api-key and --credential apiKey=...; use one of them")
		}
		creds["apiKey"] = cfg.APIKey
	}
	for _, field := range spec.Credentials {
		if strings.TrimSpace(creds[field.Key]) == "" {
			if env := strings.TrimSpace(lookupEnv(credentialEnvVar(field.Key))); env != "" {
				creds[field.Key] = env
				continue
			}
			return nil, missingCredentialError(field, false)
		}
	}
	return creds, nil
}

// credentialEnvVar maps a credential key to its environment variable name:
// "apiKey" -> "TTSCLI_CRED_API_KEY", "secretAccessKey" -> "TTSCLI_CRED_SECRET_ACCESS_KEY".
func credentialEnvVar(key string) string {
	var b strings.Builder
	b.WriteString("TTSCLI_CRED_")
	for i, r := range key {
		if i > 0 && unicode.IsUpper(r) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

func runProfileDelete(cfg cli.Config, stdout io.Writer) error {
	appCfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	profileKey, _, _, err := config.ParseProfileKey(cfg.Profile)
	if err != nil {
		return err
	}
	wasActive := appCfg.ActiveKey() == profileKey

	if err := appCfg.DeleteProfile(profileKey); err != nil {
		return err
	}

	if wasActive {
		if newKey := appCfg.ActiveKey(); newKey != "" {
			fmt.Fprintf(stdout, "Switched active profile to: %s\n", newKey)
		} else {
			fmt.Fprintln(stdout, "No active profile set. Use 'ttscli profile use' to set one.")
		}
	}

	if err := saveConfig(appCfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	fmt.Fprintf(stdout, "✓ Profile deleted: %s\n", profileKey)
	return nil
}

func runProfileUse(cfg cli.Config, stdout io.Writer) error {
	appCfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if err := appCfg.SetActive(cfg.Profile); err != nil {
		return err
	}

	if err := saveConfig(appCfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	fmt.Fprintf(stdout, "✓ Active profile set to: %s\n", cfg.Profile)
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "You can now use TTS commands without specifying --profile:")
	fmt.Fprintln(stdout, "  ttscli speak --text \"Hello world\"")
	fmt.Fprintln(stdout, "  ttscli voices")
	return nil
}

func runProfileSet(cfg cli.Config, stdout io.Writer) error {
	appCfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	profile, err := appCfg.Lookup(cfg.Profile)
	if err != nil {
		return err
	}

	if profile.Defaults == nil {
		profile.Defaults = make(map[string]string)
	}

	if cfg.DefaultVoice != "" {
		profile.Defaults["voice"] = cfg.DefaultVoice
	}
	if cfg.DefaultLang != "" {
		profile.Defaults["lang"] = cfg.DefaultLang
	}

	appCfg.Profiles[cfg.Profile] = profile
	if err := saveConfig(appCfg); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	fmt.Fprintf(stdout, "✓ Profile updated: %s\n", cfg.Profile)
	if cfg.DefaultVoice != "" {
		fmt.Fprintf(stdout, "  Default voice → %s\n", cfg.DefaultVoice)
	}
	if cfg.DefaultLang != "" {
		fmt.Fprintf(stdout, "  Default lang  → %s\n", cfg.DefaultLang)
	}
	fmt.Fprintln(stdout)
	fmt.Fprintf(stdout, "Run 'ttscli speak --text \"Hello\"' to use the new default.\n")
	return nil
}

func runProfileGet(cfg cli.Config, stdout io.Writer) error {
	appCfg, err := loadConfig()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	profile, err := appCfg.Lookup(cfg.Profile)
	if err != nil {
		return err
	}

	isActive := ""
	if appCfg.IsActive(profile) {
		isActive = " (active)"
	}

	fmt.Fprintln(stdout, "Profile Details")
	fmt.Fprintln(stdout, "───────────────")
	fmt.Fprintf(stdout, "Profile Key:   %s%s\n", cfg.Profile, isActive)
	fmt.Fprintf(stdout, "Provider:      %s\n", profile.Provider)
	fmt.Fprintf(stdout, "Name:          %s\n", profile.Name)
	for _, line := range credentialLines(profile) {
		fmt.Fprintf(stdout, "%-14s %s\n", line.label+":", line.value)
	}
	if voice, ok := profile.Defaults["voice"]; ok {
		fmt.Fprintf(stdout, "Default Voice: %s\n", voice)
	} else {
		fmt.Fprintln(stdout, "Default Voice: (not set)")
	}
	if lang, ok := profile.Defaults["lang"]; ok {
		fmt.Fprintf(stdout, "Default Language: %s\n", lang)
	} else {
		fmt.Fprintln(stdout, "Default Language: (not set)")
	}
	fmt.Fprintln(stdout)
	fmt.Fprintln(stdout, "Usage:")
	fmt.Fprintf(stdout, "  ttscli speak --text \"Hello\" --profile %s\n", cfg.Profile)
	fmt.Fprintf(stdout, "  ttscli say --text \"Hello\" --profile %s\n", cfg.Profile)
	fmt.Fprintf(stdout, "  ttscli save --text \"Hello\" --out speech.mp3 --profile %s\n", cfg.Profile)
	return nil
}
