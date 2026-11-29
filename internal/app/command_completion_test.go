package app

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/ppikrorngarn/ttscli/internal/cli"
)

func TestRunCompletionBash(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeCompletion, Completion: cli.CompletionOpts{Shell: "bash"}}, nil
	}

	var stdout bytes.Buffer
	if err := Run([]string{"completion", "bash"}, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "complete -F _ttscli_completion ttscli") ||
		!strings.Contains(out, "speak say save voices setup doctor completion profile") ||
		!strings.Contains(out, "--text -t --lang -l --voice -v --profile -p --help") ||
		!strings.Contains(out, "list create delete use get set") ||
		!strings.Contains(out, "--provider -P --name -n --api-key -k --credential -c --voice -v") ||
		!strings.Contains(out, "--voice -v --lang -l") {
		t.Fatalf("unexpected completion output: %q", out)
	}
}

func TestRunCompletionZsh(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeCompletion, Completion: cli.CompletionOpts{Shell: "zsh"}}, nil
	}

	var stdout bytes.Buffer
	if err := Run([]string{"completion", "zsh"}, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "#compdef ttscli") ||
		!strings.Contains(out, "say:Synthesize speech (alias for speak)") ||
		!strings.Contains(out, "completion:Generate shell completions") ||
		!strings.Contains(out, "profile:Manage TTS provider profiles") ||
		!strings.Contains(out, "'-t[Text to convert to speech]:text:'") ||
		!strings.Contains(out, "_values 'subcommand' list create delete use get set") ||
		!strings.Contains(out, "'--api-key[API key]:key:'") ||
		!strings.Contains(out, "'*--credential[Provider credential key=value]:credential:'") ||
		!strings.Contains(out, "_arguments -s $profile_set_flags") {
		t.Fatalf("unexpected completion output: %q", out)
	}
}

func TestRunCompletionFish(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeCompletion, Completion: cli.CompletionOpts{Shell: "fish"}}, nil
	}

	var stdout bytes.Buffer
	if err := Run([]string{"completion", "fish"}, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatalf("Run returned error: %v", err)
	}
	out := stdout.String()
	if !strings.Contains(out, "complete -c ttscli") ||
		!strings.Contains(out, "-a say -d \"Synthesize speech (alias for speak)\"") ||
		!strings.Contains(out, "-a completion") ||
		!strings.Contains(out, "-a profile") ||
		!strings.Contains(out, "-l text -s t") ||
		!strings.Contains(out, "-l profile -s p") ||
		!strings.Contains(out, "-l api-key -s k") ||
		!strings.Contains(out, "-l credential -s c") ||
		!strings.Contains(out, "-a set -d \"Update profile defaults\"") ||
		!strings.Contains(out, "__fish_seen_subcommand_from set\" -l voice -s v") ||
		!strings.Contains(out, "__fish_seen_subcommand_from set\" -l lang -s l") {
		t.Fatalf("unexpected completion output: %q", out)
	}
}

func TestCompletionScriptsIncludeAllProfileSubcommands(t *testing.T) {
	scripts := []struct {
		shell  string
		script string
	}{
		{"bash", bashCompletionScript()},
		{"zsh", zshCompletionScript()},
		{"fish", fishCompletionScript()},
	}
	subcommands := []string{
		cli.ProfileList,
		cli.ProfileCreate,
		cli.ProfileDelete,
		cli.ProfileUse,
		cli.ProfileGet,
		cli.ProfileSet,
	}
	for _, s := range scripts {
		for _, sub := range subcommands {
			if !strings.Contains(s.script, sub) {
				t.Errorf("%s completion script missing profile subcommand %q", s.shell, sub)
			}
		}
	}
}

func TestRunCompletionUnsupportedShell(t *testing.T) {
	reset := stubAppDeps()
	defer reset()

	parseArgs = func(args []string, stdout, stderr io.Writer) (cli.Command, error) {
		return cli.Command{Mode: cli.ModeCompletion, Completion: cli.CompletionOpts{Shell: "invalid"}}, nil
	}

	err := Run([]string{"completion", "invalid"}, &bytes.Buffer{}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "unsupported shell") {
		t.Fatalf("expected unsupported shell error, got: %v", err)
	}
}
