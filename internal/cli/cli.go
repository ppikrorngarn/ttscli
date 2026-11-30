package cli

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
)

const (
	appName               = "ttscli"
	defaultLanguage       = "en-US"
	helpTitle             = "ttscli - Multi-Provider Text-to-Speech CLI"
	helpDescription       = "Convert text to speech using cloud TTS providers (Google Cloud, AWS, Azure, and more)."
	helpUsageSpeak        = `  ttscli speak --text "Hello world"`
	helpUsageSayAlias     = `  ttscli say --text "Hello world"`
	helpUsageSave         = `  ttscli save --text "Hello world" --out output.mp3`
	helpUsageVoices       = "  ttscli voices --lang en-GB"
	helpExampleSpeak      = `  ttscli speak --text "Hello world, this is a test."`
	helpExampleSave       = `  ttscli save --text "Save this to a file." --out output.mp3`
	helpExampleVoices     = "  ttscli voices --lang en-GB"
	helpExampleSetup      = "  ttscli setup"
	helpExampleDoctor     = "  ttscli doctor"
	helpExampleProfile    = "  ttscli profile create --provider gcp --name work --api-key YOUR_API_KEY"
	helpExampleSpeakAlias = `  ttscli speak -t "Quick test" -l en-GB -v en-GB-Neural2-B`
	helpExampleSaveAlias  = `  ttscli save -t "Save this" -o speech.mp3`
	ModeSpeak             = "speak"
	modeSayAlias          = "say"
	ModeSave              = "save"
	ModeVoices            = "voices"
	ModeSetup             = "setup"
	ModeDoctor            = "doctor"
	ModeCompletion        = "completion"
	ModeProfile           = "profile"
	ProfileList           = "list"
	ProfileCreate         = "create"
	ProfileDelete         = "delete"
	ProfileUse            = "use"
	ProfileGet            = "get"
	ProfileSet            = "set"
)

var supportedCompletionShells = map[string]struct{}{
	"bash": {},
	"zsh":  {},
	"fish": {},
}

// Command is the parsed result of one invocation. Mode selects which of the
// per-command option structs below is populated; the others stay zero. Whether
// audio is played or saved follows from Mode (speak plays, save writes a file),
// so there is no separate Play/ListVoices flag to keep in sync.
type Command struct {
	Mode       string
	Speech     SpeechOpts     // speak, say
	Save       SaveOpts       // save
	Voices     VoicesOpts     // voices
	Completion CompletionOpts // completion
	Profile    ProfileOpts    // profile
}

// SpeechOpts holds the flags shared by speak/say and save.
type SpeechOpts struct {
	Text         string
	Lang         string
	Voice        string
	Profile      string
	HasVoiceFlag bool
	HasLangFlag  bool
}

// SaveOpts is SpeechOpts plus the output path for the save command.
type SaveOpts struct {
	SpeechOpts
	Out string
}

// VoicesOpts holds the flags for the voices command.
type VoicesOpts struct {
	Lang        string
	Profile     string
	HasLangFlag bool
}

// CompletionOpts holds the shell selected for the completion command.
type CompletionOpts struct {
	Shell string
}

// ProfileOpts holds the profile subcommand and its options. Subcommand selects
// which of Create, Key or Set is populated: Create for "create", Key for
// "delete"/"use"/"get"/"set", and Set for the defaults changed by "set".
type ProfileOpts struct {
	Subcommand string
	Create     ProfileCreateOpts
	Key        string
	Set        ProfileSetOpts
}

// ProfileCreateOpts holds the flags for "profile create".
type ProfileCreateOpts struct {
	Provider string
	Name     string
	APIKey   string
	Voice    string
	// Credentials holds extra provider credentials passed as --credential key=value.
	Credentials map[string]string
}

// ProfileSetOpts holds the default voice/language changed by "profile set".
type ProfileSetOpts struct {
	Voice string
	Lang  string
}

// credentialFlag collects repeatable --credential key=value pairs into a map.
type credentialFlag struct {
	target *map[string]string
}

func (c credentialFlag) String() string {
	if c.target == nil || *c.target == nil {
		return ""
	}
	keys := make([]string, 0, len(*c.target))
	for k := range *c.target {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+(*c.target)[k])
	}
	return strings.Join(parts, ",")
}

// UsageError marks a failure caused by invalid command-line usage. The CLI
// prints a help hint only for usage errors; runtime failures print just the
// error message.
type UsageError struct {
	Err error
}

// Error returns the underlying error message.
func (e *UsageError) Error() string { return e.Err.Error() }

// Unwrap returns the underlying error.
func (e *UsageError) Unwrap() error { return e.Err }

// usageErrorf formats a UsageError, mirroring fmt.Errorf.
func usageErrorf(format string, args ...any) error {
	return &UsageError{Err: fmt.Errorf(format, args...)}
}

// wrapFlagError classifies a flag.FlagSet parse error as a usage error,
// passing flag.ErrHelp (explicit --help) through untouched.
func wrapFlagError(err error) error {
	if errors.Is(err, flag.ErrHelp) {
		return err
	}
	return &UsageError{Err: err}
}

func (c credentialFlag) Set(raw string) error {
	key, value, found := strings.Cut(raw, "=")
	key = strings.TrimSpace(key)
	if !found || key == "" {
		return usageErrorf("invalid credential %q. Expected key=value (e.g., region=eastus)", raw)
	}
	if *c.target == nil {
		*c.target = make(map[string]string)
	}
	if _, dup := (*c.target)[key]; dup {
		return usageErrorf("credential %q was given more than once", key)
	}
	(*c.target)[key] = value
	return nil
}

// ParseArgs parses args (without the program name) into a Command. Requested
// help is printed to stdout and returns flag.ErrHelp; invalid usage returns a
// *UsageError.
func ParseArgs(args []string, stdout, stderr io.Writer) (Command, error) {
	if len(args) == 0 {
		return Command{}, usageErrorf("no command provided. Run 'ttscli --help' for usage")
	}

	switch args[0] {
	case "--help", "-h", "help":
		printHelp(stdout)
		return Command{}, flag.ErrHelp
	case ModeSpeak, modeSayAlias:
		return parseSpeakCommand(args[1:], stdout, stderr)
	case ModeSave:
		return parseSaveCommand(args[1:], stdout, stderr)
	case ModeVoices:
		return parseVoicesCommand(args[1:], stdout, stderr)
	case ModeSetup:
		return parseNoArgCommand(ModeSetup, args[1:])
	case ModeDoctor:
		return parseNoArgCommand(ModeDoctor, args[1:])
	case ModeCompletion:
		return parseCompletionCommand(args[1:])
	case ModeProfile:
		return parseProfileCommand(args[1:], stdout, stderr)
	default:
		return Command{}, usageErrorf("unknown command %q. Run 'ttscli --help' for available commands", args[0])
	}
}

// parseNoArgCommand handles commands that take no arguments (setup, doctor).
func parseNoArgCommand(mode string, args []string) (Command, error) {
	cmd := Command{Mode: mode}
	if len(args) > 0 {
		return cmd, usageErrorf("%s does not accept arguments: %s", mode, strings.Join(args, " "))
	}
	return cmd, nil
}

func parseCompletionCommand(args []string) (Command, error) {
	cmd := Command{Mode: ModeCompletion}
	if len(args) == 0 {
		return cmd, usageErrorf("please specify a shell: bash, zsh, or fish")
	}
	if len(args) > 1 {
		return cmd, usageErrorf("too many arguments. Expected one shell: bash, zsh, or fish")
	}

	shell := strings.ToLower(strings.TrimSpace(args[0]))
	if _, ok := supportedCompletionShells[shell]; !ok {
		return cmd, usageErrorf("unsupported shell %q. Supported shells: bash, zsh, fish", args[0])
	}
	cmd.Completion.Shell = shell
	return cmd, nil
}

// parseFlags runs fs.Parse and routes the flag package's output: requested help
// (flag.ErrHelp) goes to stdout so it can be piped, while error messages and the
// usage printed alongside them go to stderr.
func parseFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer) error {
	var buf bytes.Buffer
	fs.SetOutput(&buf)
	err := fs.Parse(args)
	if err == flag.ErrHelp {
		_, _ = stdout.Write(buf.Bytes())
	} else {
		_, _ = stderr.Write(buf.Bytes())
	}
	if err != nil {
		return wrapFlagError(err)
	}
	return nil
}

func addLangFlag(fs *flag.FlagSet, target *string, usage string) {
	fs.StringVar(target, "lang", defaultLanguage, usage)
	fs.StringVar(target, "l", defaultLanguage, "Language code (shorthand)")
}

func addVoiceFlag(fs *flag.FlagSet, target *string, usage string) {
	fs.StringVar(target, "voice", "", usage)
	fs.StringVar(target, "v", "", "Voice name (shorthand)")
}

func addProfileFlag(fs *flag.FlagSet, target *string) {
	fs.StringVar(target, "profile", "", "Profile to use (e.g., gcp:default)")
	fs.StringVar(target, "p", "", "Profile to use (shorthand)")
}

func markExplicitSpeechFlags(fs *flag.FlagSet, opts *SpeechOpts) {
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "voice", "v":
			opts.HasVoiceFlag = true
		case "lang", "l":
			opts.HasLangFlag = true
		}
	})
}

func markExplicitVoiceListFlags(fs *flag.FlagSet, opts *VoicesOpts) {
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "lang" || f.Name == "l" {
			opts.HasLangFlag = true
		}
	})
}

func parseSpeakCommand(args []string, stdout, stderr io.Writer) (Command, error) {
	cmd := Command{Mode: ModeSpeak}
	fs := flag.NewFlagSet(appName+" speak", flag.ContinueOnError)

	fs.StringVar(&cmd.Speech.Text, "text", "", "Text to convert to speech")
	fs.StringVar(&cmd.Speech.Text, "t", "", "Text to convert to speech (shorthand)")
	addLangFlag(fs, &cmd.Speech.Lang, "Language code (e.g., en-US, en-GB, fr-FR)")
	addVoiceFlag(fs, &cmd.Speech.Voice, "Voice name for synthesis (default: profile voice, then the provider default)")
	addProfileFlag(fs, &cmd.Speech.Profile)

	if err := parseFlags(fs, args, stdout, stderr); err != nil {
		return cmd, err
	}
	markExplicitSpeechFlags(fs, &cmd.Speech)

	if fs.NArg() > 0 {
		return cmd, usageErrorf("unexpected arguments: %s. Use --text or -t to provide text", strings.Join(fs.Args(), " "))
	}
	if cmd.Speech.Text == "" {
		return cmd, usageErrorf("text is required. Use --text or -t to provide text to synthesize")
	}
	return cmd, nil
}

func parseSaveCommand(args []string, stdout, stderr io.Writer) (Command, error) {
	cmd := Command{Mode: ModeSave}
	fs := flag.NewFlagSet(appName+" save", flag.ContinueOnError)

	fs.StringVar(&cmd.Save.Text, "text", "", "Text to convert to speech")
	fs.StringVar(&cmd.Save.Text, "t", "", "Text to convert to speech (shorthand)")
	fs.StringVar(&cmd.Save.Out, "out", "", "Path to save the output MP3 file (e.g., output.mp3)")
	fs.StringVar(&cmd.Save.Out, "o", "", "Path to save the output MP3 file (shorthand)")
	addLangFlag(fs, &cmd.Save.Lang, "Language code (e.g., en-US, en-GB, fr-FR)")
	addVoiceFlag(fs, &cmd.Save.Voice, "Voice name for synthesis (default: profile voice, then the provider default)")
	addProfileFlag(fs, &cmd.Save.Profile)

	if err := parseFlags(fs, args, stdout, stderr); err != nil {
		return cmd, err
	}
	markExplicitSpeechFlags(fs, &cmd.Save.SpeechOpts)

	if fs.NArg() > 0 {
		return cmd, usageErrorf("unexpected arguments: %s. Use --text/-t and --out/-o", strings.Join(fs.Args(), " "))
	}
	if cmd.Save.Text == "" {
		return cmd, usageErrorf("text is required. Use --text or -t to provide text to synthesize")
	}
	if cmd.Save.Out == "" {
		return cmd, usageErrorf("output path is required. Use --out or -o to specify the MP3 file path")
	}
	return cmd, nil
}

func parseVoicesCommand(args []string, stdout, stderr io.Writer) (Command, error) {
	cmd := Command{Mode: ModeVoices}
	fs := flag.NewFlagSet(appName+" voices", flag.ContinueOnError)
	addLangFlag(fs, &cmd.Voices.Lang, "Language code to filter voices (e.g., en-US, en-GB)")
	addProfileFlag(fs, &cmd.Voices.Profile)

	if err := parseFlags(fs, args, stdout, stderr); err != nil {
		return cmd, err
	}
	markExplicitVoiceListFlags(fs, &cmd.Voices)

	if fs.NArg() > 0 {
		return cmd, usageErrorf("unexpected arguments: %s. Use --lang or -l to filter by language", strings.Join(fs.Args(), " "))
	}
	return cmd, nil
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, helpTitle)
	fmt.Fprintln(w, helpDescription)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  speak       Synthesize text and play audio immediately (alias: say)")
	fmt.Fprintln(w, "  save        Synthesize text and save to MP3 file")
	fmt.Fprintln(w, "  voices      List available voices for a language")
	fmt.Fprintln(w, "  setup       Run interactive first-time setup")
	fmt.Fprintln(w, "  doctor      Run diagnostics to check configuration")
	fmt.Fprintln(w, "  completion  Generate shell completion scripts")
	fmt.Fprintln(w, "  profile     Manage TTS provider profiles")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ttscli <command> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, helpUsageSpeak)
	fmt.Fprintln(w, helpUsageSayAlias)
	fmt.Fprintln(w, helpUsageSave)
	fmt.Fprintln(w, helpUsageVoices)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "More Examples:")
	fmt.Fprintln(w, helpExampleSpeak)
	fmt.Fprintln(w, helpExampleSave)
	fmt.Fprintln(w, helpExampleVoices)
	fmt.Fprintln(w, helpExampleSpeakAlias)
	fmt.Fprintln(w, helpExampleSaveAlias)
	fmt.Fprintln(w, helpExampleSetup)
	fmt.Fprintln(w, helpExampleDoctor)
	fmt.Fprintln(w, helpExampleProfile)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	fmt.Fprintln(w, "  -t, --text      Text to convert to speech (speak/save)")
	fmt.Fprintln(w, "  -o, --out       Output MP3 file path (save)")
	fmt.Fprintln(w, "  -l, --lang      Language code (default: en-US)")
	fmt.Fprintln(w, "  -v, --voice     Voice name (default: profile voice, then the provider default)")
	fmt.Fprintln(w, "  -p, --profile   Profile to use (e.g., gcp:default)")
	fmt.Fprintln(w, "  --version       Print version information")
	fmt.Fprintln(w, "  --help, -h      Show this help message")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Profiles:")
	fmt.Fprintln(w, "  Profiles store provider credentials and default settings.")
	fmt.Fprintln(w, "  Format: provider:name (e.g., gcp:default, aws:work)")
	fmt.Fprintln(w, "  Run 'ttscli profile --help' for profile management.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Documentation: https://github.com/ppikrorngarn/ttscli")
}

func printProfileHelp(w io.Writer) {
	fmt.Fprintln(w, "ttscli profile - Manage TTS provider profiles")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  ttscli profile <subcommand> [flags]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  list                     List all configured profiles")
	fmt.Fprintln(w, "  create                   Create a new profile")
	fmt.Fprintln(w, "  delete <provider:name>   Delete a profile")
	fmt.Fprintln(w, "  use <provider:name>      Set the active profile")
	fmt.Fprintln(w, "  get <provider:name>      Show profile details")
	fmt.Fprintln(w, "  set <provider:name>      Update default voice and/or language")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Examples:")
	fmt.Fprintln(w, helpExampleProfile)
	fmt.Fprintln(w, "  ttscli profile use gcp:work")
	fmt.Fprintln(w, "  ttscli profile set gcp:work --voice en-US-Chirp3-HD-Kore --lang en-US")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Profiles store provider credentials and default settings.")
	fmt.Fprintln(w, "Format: provider:name (e.g., gcp:default, aws:work)")
	fmt.Fprintln(w, "Run 'ttscli profile create --help' for the create flags.")
}

func parseProfileCommand(args []string, stdout, stderr io.Writer) (Command, error) {
	cmd := Command{Mode: ModeProfile}
	if len(args) == 0 {
		return cmd, usageErrorf("profile subcommand required. Use: list, create, delete, use, get, or set. Run 'ttscli profile --help' for details")
	}

	subcommand := args[0]
	if subcommand == "-h" || subcommand == "--help" || subcommand == "help" {
		printProfileHelp(stdout)
		return cmd, flag.ErrHelp
	}
	cmd.Profile.Subcommand = subcommand

	switch subcommand {
	case ProfileList:
		if len(args) > 1 {
			return cmd, usageErrorf("list does not accept arguments. Usage: ttscli profile list")
		}
		return cmd, nil
	case ProfileCreate:
		fs := flag.NewFlagSet(appName+" profile create", flag.ContinueOnError)
		fs.StringVar(&cmd.Profile.Create.APIKey, "api-key", "", "API key for the provider (same as --credential apiKey=KEY)")
		fs.StringVar(&cmd.Profile.Create.APIKey, "k", "", "API key (shorthand)")
		fs.Var(credentialFlag{&cmd.Profile.Create.Credentials}, "credential", "Provider credential as key=value; repeat for several (e.g., -c region=eastus)")
		fs.Var(credentialFlag{&cmd.Profile.Create.Credentials}, "c", "Provider credential as key=value (shorthand)")
		fs.StringVar(&cmd.Profile.Create.Provider, "provider", "", "Provider name (e.g., gcp)")
		fs.StringVar(&cmd.Profile.Create.Provider, "P", "", "Provider name (shorthand)")
		fs.StringVar(&cmd.Profile.Create.Name, "name", "", "Profile name")
		fs.StringVar(&cmd.Profile.Create.Name, "n", "", "Profile name (shorthand)")
		fs.StringVar(&cmd.Profile.Create.Voice, "voice", "", "Default voice for this profile")
		fs.StringVar(&cmd.Profile.Create.Voice, "v", "", "Default voice (shorthand)")
		if err := parseFlags(fs, args[1:], stdout, stderr); err != nil {
			return cmd, err
		}
		if fs.NArg() > 0 {
			return cmd, usageErrorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		return cmd, nil
	case ProfileDelete, ProfileUse, ProfileGet:
		if len(args) < 2 {
			return cmd, usageErrorf("profile key required. Usage: ttscli profile %s gcp:default", subcommand)
		}
		if len(args) > 2 {
			return cmd, usageErrorf("too many arguments. Usage: ttscli profile %s gcp:default", subcommand)
		}
		cmd.Profile.Key = args[1]
		return cmd, nil
	case ProfileSet:
		if len(args) < 2 {
			return cmd, usageErrorf("profile key required. Usage: ttscli profile set gcp:default --voice en-US-Chirp3-HD-Kore")
		}
		cmd.Profile.Key = args[1]
		fs := flag.NewFlagSet(appName+" profile set", flag.ContinueOnError)
		fs.StringVar(&cmd.Profile.Set.Voice, "voice", "", "Default voice for this profile")
		fs.StringVar(&cmd.Profile.Set.Voice, "v", "", "Default voice (shorthand)")
		fs.StringVar(&cmd.Profile.Set.Lang, "lang", "", "Default language for this profile")
		fs.StringVar(&cmd.Profile.Set.Lang, "l", "", "Default language (shorthand)")
		if err := parseFlags(fs, args[2:], stdout, stderr); err != nil {
			return cmd, err
		}
		if fs.NArg() > 0 {
			return cmd, usageErrorf("unexpected arguments: %s", strings.Join(fs.Args(), " "))
		}
		if cmd.Profile.Set.Voice == "" && cmd.Profile.Set.Lang == "" {
			return cmd, usageErrorf("at least one flag required: --voice or --lang")
		}
		return cmd, nil
	default:
		return cmd, usageErrorf("unknown profile subcommand %q. Use: list, create, delete, use, get, or set", subcommand)
	}
}
