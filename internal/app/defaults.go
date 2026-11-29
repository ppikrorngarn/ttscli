package app

import (
	"sort"
	"strings"
	"unicode"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

// resolveProfileDefaults fills in language and voice when flags were not given.
// Language: flag, then profile default. Voice: flag, then the profile default
// voice (only while the resolved language is the one that voice was saved
// for), then the provider spec's default voice for the resolved language. A
// zero Spec (provider unknown to the registry) skips that last step.
func resolveProfileDefaults(opts cli.SpeechOpts, profile config.Profile, spec tts.Spec) cli.SpeechOpts {
	if !opts.HasLangFlag && profile.Defaults["lang"] != "" {
		opts.Lang = profile.Defaults["lang"]
	}
	if !opts.HasVoiceFlag && profile.Defaults["voice"] != "" && profileVoiceMatchesLang(profile, opts.Lang) {
		opts.Voice = profile.Defaults["voice"]
	}
	if opts.Voice == "" {
		opts.Voice = spec.DefaultVoiceFor(opts.Lang)
	}
	return opts
}

// profileVoiceMatchesLang reports whether the profile's default voice may be
// used for lang: either the profile has no default language, or it matches.
// A voice saved for en-US must not be forced onto a --lang fr-FR request.
func profileVoiceMatchesLang(profile config.Profile, lang string) bool {
	profileLang := profile.Defaults["lang"]
	return profileLang == "" || strings.EqualFold(profileLang, lang)
}

// credentialLabel turns a credential key into a display label by splitting
// camelCase: "region" -> "Region", "subscriptionKey" -> "Subscription Key".
// It is the fallback for keys with no declared Label (and for providers the
// registry does not know). Providers that need a specific spelling, such as
// "apiKey" -> "API Key", set CredentialField.Label instead.
func credentialLabel(key string) string {
	var b strings.Builder
	for i, r := range key {
		if i == 0 {
			b.WriteRune(unicode.ToUpper(r))
			continue
		}
		if unicode.IsUpper(r) {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// credentialFieldLabel returns the display label for a declared credential
// field: its Label when set, otherwise the generic derivation from its Key.
func credentialFieldLabel(field tts.CredentialField) string {
	if strings.TrimSpace(field.Label) != "" {
		return field.Label
	}
	return credentialLabel(field.Key)
}

// credentialLine is one "Label: value" pair ready for display.
type credentialLine struct {
	label string
	value string
}

// credentialLines renders every credential the provider declares, masking
// secrets. For a provider the registry does not know, every value is masked.
func credentialLines(profile config.Profile) []credentialLine {
	spec, known := lookupSpec(profile.Provider)
	if !known {
		keys := make([]string, 0, len(profile.Credentials))
		for k := range profile.Credentials {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		lines := make([]credentialLine, 0, len(keys))
		for _, k := range keys {
			lines = append(lines, credentialLine{credentialLabel(k), maskAPIKey(credentialString(profile, k))})
		}
		return lines
	}
	lines := make([]credentialLine, 0, len(spec.Credentials))
	for _, field := range spec.Credentials {
		value := credentialString(profile, field.Key)
		switch {
		case field.Secret:
			value = maskAPIKey(value)
		case strings.TrimSpace(value) == "":
			value = "(not set)"
		}
		lines = append(lines, credentialLine{credentialFieldLabel(field), value})
	}
	return lines
}

// credentialString returns the trimmed string value stored under key, or "".
func credentialString(profile config.Profile, key string) string {
	return strings.TrimSpace(profile.Credentials[key])
}

// maskAPIKey hides all but the last four characters of the key for display.
func maskAPIKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "(not set)"
	}
	if len(trimmed) <= 4 {
		return "****"
	}
	return "****" + trimmed[len(trimmed)-4:]
}
