package cli

import (
	"bytes"
	"errors"
	"flag"
	"strings"
	"testing"
)

func TestParseCLIArgsVoices(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"voices", "--lang", "en-GB"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeVoices {
		t.Fatalf("expected voices mode, got %+v", cmd)
	}
	if cmd.Voices.Lang != "en-GB" {
		t.Fatalf("expected lang en-GB, got %q", cmd.Voices.Lang)
	}
	if !cmd.Voices.HasLangFlag {
		t.Fatalf("expected HasLangFlag=true")
	}
}

func TestParseCLIArgsVoicesShorthandLang(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"voices", "-l", "en-GB"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeVoices {
		t.Fatalf("expected voices mode, got %+v", cmd)
	}
	if cmd.Voices.Lang != "en-GB" {
		t.Fatalf("expected lang en-GB, got %q", cmd.Voices.Lang)
	}
	if !cmd.Voices.HasLangFlag {
		t.Fatalf("expected HasLangFlag=true")
	}
}

func TestParseCLIArgsSpeakMissingText(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"speak"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for missing text")
	}
	if !strings.Contains(err.Error(), "--text or -t") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsNoArgsHintsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for no command")
	}
	if !strings.Contains(err.Error(), "ttscli --help") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsValidSpeak(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"speak", "--text", "hello"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeSpeak {
		t.Fatalf("expected mode %q, got %+v", ModeSpeak, cmd)
	}
	if cmd.Speech.Text != "hello" {
		t.Fatalf("expected text hello, got %q", cmd.Speech.Text)
	}
	if cmd.Save.Out != "" {
		t.Fatalf("expected empty save output for speak, got %q", cmd.Save.Out)
	}
	if cmd.Speech.Lang != DefaultLanguage || cmd.Speech.Voice != "" {
		t.Fatalf("unexpected defaults: lang=%q voice=%q", cmd.Speech.Lang, cmd.Speech.Voice)
	}
}

func TestParseCLIArgsSpeakTracksVoiceAndLangFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"speak", "--text", "hello", "--voice", "en-US-Chirp3-HD-Achernar", "--lang", "en-US"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if !cmd.Speech.HasVoiceFlag || !cmd.Speech.HasLangFlag {
		t.Fatalf("expected voice/lang flags to be marked as set, got %+v", cmd)
	}
}

func TestParseCLIArgsSpeakShorthandFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"speak", "-t", "hello", "-v", "en-US-Chirp3-HD-Achernar", "-l", "en-US"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeSpeak {
		t.Fatalf("expected mode %q, got %+v", ModeSpeak, cmd)
	}
	if cmd.Speech.Text != "hello" {
		t.Fatalf("expected text hello, got %q", cmd.Speech.Text)
	}
	if cmd.Speech.Voice != "en-US-Chirp3-HD-Achernar" || cmd.Speech.Lang != "en-US" {
		t.Fatalf("unexpected voice/lang values: %+v", cmd)
	}
	if !cmd.Speech.HasVoiceFlag || !cmd.Speech.HasLangFlag {
		t.Fatalf("expected voice/lang shorthand flags to be marked as set, got %+v", cmd)
	}
}

func TestParseCLIArgsSayIsAliasForSpeak(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"say", "--text", "hello"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeSpeak {
		t.Fatalf("expected mode %q, got %+v", ModeSpeak, cmd)
	}
	if cmd.Speech.Text != "hello" {
		t.Fatalf("expected text hello, got %q", cmd.Speech.Text)
	}
}

func TestParseCLIArgsSayShorthandFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"say", "-t", "hello", "-v", "en-US-Chirp3-HD-Achernar", "-l", "en-US"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Speech.Voice != "en-US-Chirp3-HD-Achernar" || cmd.Speech.Lang != "en-US" {
		t.Fatalf("unexpected voice/lang values: %+v", cmd)
	}
}

func TestParseCLIArgsSaveMissingText(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"save", "--out", "out.mp3"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for missing text")
	}
	if !strings.Contains(err.Error(), "--text or -t") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsSaveMissingOut(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"save", "--text", "hello"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected error for missing output path")
	}
	if !strings.Contains(err.Error(), "--out or -o") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsValidSave(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"save", "--text", "hello", "--out", "out.mp3"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeSave {
		t.Fatalf("expected mode %q, got %+v", ModeSave, cmd)
	}
	if cmd.Save.Text != "hello" || cmd.Save.Out != "out.mp3" {
		t.Fatalf("unexpected save config: %+v", cmd)
	}
}

func TestParseCLIArgsValidSaveShorthandFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"save", "-t", "hello", "-o", "out.mp3", "-l", "en-US", "-v", "en-US-Chirp3-HD-Achernar"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeSave {
		t.Fatalf("expected mode %q, got %+v", ModeSave, cmd)
	}
	if cmd.Save.Text != "hello" || cmd.Save.Out != "out.mp3" {
		t.Fatalf("unexpected save config: %+v", cmd)
	}
	if cmd.Save.Voice != "en-US-Chirp3-HD-Achernar" || cmd.Save.Lang != "en-US" {
		t.Fatalf("unexpected voice/lang values: %+v", cmd)
	}
	if !cmd.Save.HasVoiceFlag || !cmd.Save.HasLangFlag {
		t.Fatalf("expected voice/lang shorthand flags to be marked as set, got %+v", cmd)
	}
}

func TestParseCLIArgsHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"--help"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected help error")
	}
	if err != flag.ErrHelp {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
	helpText := stdout.String()
	if !strings.Contains(helpText, "ttscli speak --text") ||
		!strings.Contains(helpText, "ttscli save --text") ||
		!strings.Contains(helpText, "ttscli voices --lang") ||
		!strings.Contains(helpText, "ttscli setup") ||
		!strings.Contains(helpText, "-t, --text") ||
		!strings.Contains(helpText, "Commands:") {
		t.Fatalf("help text missing usage examples, got: %q", helpText)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected requested help on stdout only, stderr got: %q", stderr.String())
	}
}

func TestParseCLIArgsHelpTokensGoToStdout(t *testing.T) {
	for _, token := range []string{"--help", "-h", "help"} {
		var stdout, stderr bytes.Buffer
		_, err := ParseArgs([]string{token}, &stdout, &stderr)
		if err != flag.ErrHelp {
			t.Fatalf("%q: expected flag.ErrHelp, got %v", token, err)
		}
		if !strings.Contains(stdout.String(), "Commands:") {
			t.Fatalf("%q: expected help on stdout, got: %q", token, stdout.String())
		}
		if stderr.Len() != 0 {
			t.Fatalf("%q: expected empty stderr, got: %q", token, stderr.String())
		}
	}
}

func TestParseCLIArgsSpeakHelpShowsShorthandFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"speak", "--help"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected help error")
	}
	if err != flag.ErrHelp {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
	helpText := stdout.String()
	if !strings.Contains(helpText, "-t string") ||
		!strings.Contains(helpText, "-text string") ||
		!strings.Contains(helpText, "-v string") ||
		!strings.Contains(helpText, "-voice string") {
		t.Fatalf("speak help text missing shorthand flags, got: %q", helpText)
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected requested help on stdout only, stderr got: %q", stderr.String())
	}
}

func TestParseCLIArgsFlagErrorGoesToStderr(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"speak", "--bogus"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unknown flag error")
	}
	if !strings.Contains(stderr.String(), "flag provided but not defined") {
		t.Fatalf("expected flag error on stderr, got: %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout for a flag error, got: %q", stdout.String())
	}
}

func TestParseCLIArgsSpeakUnexpectedPositionalArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"speak", "--text", "hello", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unexpected positional arguments error")
	}
	if !strings.Contains(err.Error(), "unexpected arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsSpeakRejectsLegacyOutputFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"speak", "--text", "hello", "--play"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unknown flag error for --play")
	}
	if !strings.Contains(err.Error(), "flag provided but not defined") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsUnsupportedCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"play"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unknown command error")
	}
	if !strings.Contains(err.Error(), "unknown command") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsSetupRejectsPositionalArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"setup", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unexpected positional arguments error")
	}
	if !strings.Contains(err.Error(), "does not accept arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsDoctor(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"doctor"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeDoctor {
		t.Fatalf("expected mode %q, got %+v", ModeDoctor, cmd)
	}
}

func TestParseCLIArgsDoctorRejectsPositionalArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"doctor", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unexpected positional arguments error")
	}
	if !strings.Contains(err.Error(), "does not accept arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsCompletion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"completion", "zsh"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeCompletion || cmd.Completion.Shell != "zsh" {
		t.Fatalf("unexpected completion config: %+v", cmd)
	}
}

func TestParseCLIArgsCompletionRequiresShell(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"completion"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected missing shell error")
	}
	if !strings.Contains(err.Error(), "please specify a shell") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsCompletionUnsupportedShell(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"completion", "powershell"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unsupported shell error")
	}
	if !strings.Contains(err.Error(), "unsupported shell") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsCompletionRejectsExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"completion", "zsh", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected unexpected positional arguments error")
	}
	if !strings.Contains(err.Error(), "too many arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsSpeakWithProfileFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"speak", "--text", "hello", "--profile", "gcp:work"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Speech.Profile != "gcp:work" {
		t.Errorf("expected profile gcp:work, got %q", cmd.Speech.Profile)
	}
}

func TestParseCLIArgsSpeakWithProfileShorthand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"speak", "--text", "hello", "-p", "gcp:work"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Speech.Profile != "gcp:work" {
		t.Errorf("expected profile gcp:work, got %q", cmd.Speech.Profile)
	}
}

func TestParseCLIArgsSaveWithProfileFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"save", "--text", "hello", "--out", "out.mp3", "--profile", "gcp:work"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Save.Profile != "gcp:work" {
		t.Errorf("expected profile gcp:work, got %q", cmd.Save.Profile)
	}
}

func TestParseCLIArgsVoicesWithProfileFlag(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"voices", "--profile", "gcp:work"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Voices.Profile != "gcp:work" {
		t.Errorf("expected profile gcp:work, got %q", cmd.Voices.Profile)
	}
}

func TestParseCLIArgsProfileNoSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "profile subcommand required") {
		t.Fatalf("expected missing subcommand error, got: %v", err)
	}
}

func TestParseCLIArgsProfileHelp(t *testing.T) {
	for _, token := range []string{"--help", "-h", "help"} {
		var stdout, stderr bytes.Buffer
		_, err := ParseArgs([]string{"profile", token}, &stdout, &stderr)
		if err != flag.ErrHelp {
			t.Fatalf("%q: expected flag.ErrHelp, got %v", token, err)
		}
		out := stdout.String()
		if !strings.Contains(out, "Subcommands:") ||
			!strings.Contains(out, "create") ||
			!strings.Contains(out, "delete <provider:name>") ||
			!strings.Contains(out, "set <provider:name>") {
			t.Fatalf("%q: profile help missing subcommands, got: %q", token, out)
		}
		if stderr.Len() != 0 {
			t.Fatalf("%q: expected empty stderr, got: %q", token, stderr.String())
		}
	}
}

func TestParseCLIArgsProfileCreateHelpGoesToStdout(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "create", "--help"}, &stdout, &stderr)
	if err != flag.ErrHelp {
		t.Fatalf("expected flag.ErrHelp, got %v", err)
	}
	if !strings.Contains(stdout.String(), "-provider") {
		t.Fatalf("expected create flags on stdout, got: %q", stdout.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected empty stderr, got: %q", stderr.String())
	}
}

func TestParseCLIArgsProfileList(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "list"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeProfile || cmd.Profile.Subcommand != ProfileList {
		t.Errorf("unexpected profile list config: %+v", cmd)
	}
}

func TestParseCLIArgsProfileListRejectsExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "list", "extra"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "does not accept arguments") {
		t.Fatalf("expected unexpected positional args error, got: %v", err)
	}
}

func TestParseCLIArgsProfileCreate(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "create", "--provider", "gcp", "--name", "work", "--api-key", "mykey"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeProfile || cmd.Profile.Subcommand != ProfileCreate {
		t.Errorf("unexpected mode/subcommand: %+v", cmd)
	}
	if cmd.Profile.Create.Provider != "gcp" {
		t.Errorf("expected provider gcp, got %q", cmd.Profile.Create.Provider)
	}
	if cmd.Profile.Create.Name != "work" {
		t.Errorf("expected name work, got %q", cmd.Profile.Create.Name)
	}
	if cmd.Profile.Create.APIKey != "mykey" {
		t.Errorf("expected api-key mykey, got %q", cmd.Profile.Create.APIKey)
	}
}

func TestParseCLIArgsProfileCreateCredentials(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "create", "-P", "fake", "-n", "work", "--credential", "token=abc", "-c", "region=eastus"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	creds := cmd.Profile.Create.Credentials
	if creds["token"] != "abc" || creds["region"] != "eastus" || len(creds) != 2 {
		t.Errorf("unexpected credentials: %v", creds)
	}
	if cmd.Profile.Create.APIKey != "" {
		t.Errorf("api key should be empty when only --credential is used, got %q", cmd.Profile.Create.APIKey)
	}
}

func TestParseCLIArgsProfileCreateCredentialValueMayContainEquals(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "create", "-P", "fake", "-n", "work", "-c", "token=a=b=="}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Profile.Create.Credentials["token"] != "a=b==" {
		t.Errorf("expected value split on first '=' only, got %q", cmd.Profile.Create.Credentials["token"])
	}
}

func TestParseCLIArgsProfileCreateCredentialBadFormat(t *testing.T) {
	for _, raw := range []string{"token", "=abc", "  =abc"} {
		var stdout, stderr bytes.Buffer
		_, err := ParseArgs([]string{"profile", "create", "-P", "fake", "-n", "work", "-c", raw}, &stdout, &stderr)
		if err == nil || !strings.Contains(err.Error(), "Expected key=value") {
			t.Errorf("%q: expected key=value format error, got: %v", raw, err)
		}
	}
}

func TestParseCLIArgsProfileCreateCredentialDuplicateKey(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "create", "-P", "fake", "-n", "work", "-c", "token=a", "-c", "token=b"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "more than once") {
		t.Fatalf("expected duplicate key error, got: %v", err)
	}
}

func TestCredentialFlagString(t *testing.T) {
	var m map[string]string
	f := credentialFlag{&m}
	if got := f.String(); got != "" {
		t.Errorf("expected empty String() for nil map, got %q", got)
	}
	_ = f.Set("b=2")
	_ = f.Set("a=1")
	if got := f.String(); got != "a=1,b=2" {
		t.Errorf("expected sorted key=value list, got %q", got)
	}
}

func TestParseCLIArgsProfileDelete(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "delete", "gcp:default"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Profile.Subcommand != ProfileDelete || cmd.Profile.Key != "gcp:default" {
		t.Errorf("unexpected profile delete config: %+v", cmd)
	}
}

func TestParseCLIArgsProfileDeleteMissingKey(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "delete"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "profile key required") {
		t.Fatalf("expected missing key error, got: %v", err)
	}
}

func TestParseCLIArgsProfileDeleteRejectsExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "delete", "gcp:default", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected too many arguments error")
	}
	if !strings.Contains(err.Error(), "too many arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsProfileUse(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "use", "gcp:default"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Profile.Subcommand != ProfileUse || cmd.Profile.Key != "gcp:default" {
		t.Errorf("unexpected profile use config: %+v", cmd)
	}
}

func TestParseCLIArgsProfileUseMissingKey(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "use"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "profile key required") {
		t.Fatalf("expected missing key error, got: %v", err)
	}
}

func TestParseCLIArgsProfileUseRejectsExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "use", "gcp:default", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected too many arguments error")
	}
	if !strings.Contains(err.Error(), "too many arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsProfileGet(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "get", "gcp:default"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Profile.Subcommand != ProfileGet || cmd.Profile.Key != "gcp:default" {
		t.Errorf("unexpected profile get config: %+v", cmd)
	}
}

func TestParseCLIArgsProfileGetMissingKey(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "get"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "profile key required") {
		t.Fatalf("expected missing key error, got: %v", err)
	}
}

func TestParseCLIArgsProfileGetRejectsExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "get", "gcp:default", "extra"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("expected too many arguments error")
	}
	if !strings.Contains(err.Error(), "too many arguments") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseCLIArgsProfileUnsupportedSubcommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "rename"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "unknown profile subcommand") {
		t.Fatalf("expected unsupported subcommand error, got: %v", err)
	}
}

func TestParseCLIArgsProfileSet(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "set", "gcp:default", "--voice", "en-US-Chirp3-HD-Kore"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Mode != ModeProfile || cmd.Profile.Subcommand != ProfileSet {
		t.Errorf("unexpected mode/subcommand: %+v", cmd)
	}
	if cmd.Profile.Key != "gcp:default" {
		t.Errorf("expected profile gcp:default, got %q", cmd.Profile.Key)
	}
	if cmd.Profile.Set.Voice != "en-US-Chirp3-HD-Kore" {
		t.Errorf("expected voice en-US-Chirp3-HD-Kore, got %q", cmd.Profile.Set.Voice)
	}
}

func TestParseCLIArgsProfileSetWithLang(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "set", "gcp:default", "--voice", "en-US-Chirp3-HD-Kore", "--lang", "en-US"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Profile.Set.Voice != "en-US-Chirp3-HD-Kore" {
		t.Errorf("expected voice en-US-Chirp3-HD-Kore, got %q", cmd.Profile.Set.Voice)
	}
	if cmd.Profile.Set.Lang != "en-US" {
		t.Errorf("expected lang en-US, got %q", cmd.Profile.Set.Lang)
	}
}

func TestParseCLIArgsProfileSetShorthandFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	cmd, err := ParseArgs([]string{"profile", "set", "gcp:default", "-v", "en-US-Chirp3-HD-Kore", "-l", "en-US"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("ParseArgs returned error: %v", err)
	}
	if cmd.Profile.Set.Voice != "en-US-Chirp3-HD-Kore" {
		t.Errorf("expected voice en-US-Chirp3-HD-Kore, got %q", cmd.Profile.Set.Voice)
	}
	if cmd.Profile.Set.Lang != "en-US" {
		t.Errorf("expected lang en-US, got %q", cmd.Profile.Set.Lang)
	}
}

func TestParseCLIArgsProfileSetMissingKey(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "set"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "profile key required") {
		t.Fatalf("expected missing key error, got: %v", err)
	}
}

func TestParseCLIArgsProfileSetMissingFlags(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "set", "gcp:default"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "at least one flag required") {
		t.Fatalf("expected at least one flag error, got: %v", err)
	}
}

func TestParseCLIArgsProfileSetRejectsExtraArgs(t *testing.T) {
	var stdout, stderr bytes.Buffer
	_, err := ParseArgs([]string{"profile", "set", "gcp:default", "--voice", "en-US-Chirp3-HD-Kore", "extra"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "unexpected arguments") {
		t.Fatalf("expected unexpected arguments error, got: %v", err)
	}
}

func TestParseCLIArgsUsageErrorType(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "no command", args: []string{}},
		{name: "unknown command", args: []string{"play"}},
		{name: "speak missing text", args: []string{"speak"}},
		{name: "save missing out", args: []string{"save", "--text", "hello"}},
		{name: "unknown flag", args: []string{"speak", "--text", "hello", "--play"}},
		{name: "unexpected positional", args: []string{"voices", "extra"}},
		{name: "setup extra args", args: []string{"setup", "extra"}},
		{name: "doctor extra args", args: []string{"doctor", "extra"}},
		{name: "completion missing shell", args: []string{"completion"}},
		{name: "completion unsupported shell", args: []string{"completion", "powershell"}},
		{name: "profile missing subcommand", args: []string{"profile"}},
		{name: "profile unknown subcommand", args: []string{"profile", "rename"}},
		{name: "profile create bad credential", args: []string{"profile", "create", "-c", "token"}},
		{name: "profile set missing flags", args: []string{"profile", "set", "gcp:default"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			_, err := ParseArgs(tt.args, &bytes.Buffer{}, &stderr)
			var usageErr *UsageError
			if !errors.As(err, &usageErr) {
				t.Fatalf("expected *UsageError, got %T: %v", err, err)
			}
		})
	}
}

func TestParseCLIArgsHelpIsNotUsageError(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"speak", "--help"}, {"profile", "create", "--help"}} {
		var stderr bytes.Buffer
		_, err := ParseArgs(args, &bytes.Buffer{}, &stderr)
		if err != flag.ErrHelp {
			t.Fatalf("%v: expected flag.ErrHelp passthrough, got %v", args, err)
		}
	}
}

func TestUsageErrorMessageAndUnwrap(t *testing.T) {
	cause := errors.New("bad flag")
	err := &UsageError{Err: cause}
	if err.Error() != cause.Error() {
		t.Fatalf("expected message %q, got %q", cause.Error(), err.Error())
	}
	if !errors.Is(err, cause) {
		t.Fatal("expected UsageError to unwrap to its cause")
	}
}
