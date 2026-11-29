package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/ppikrorngarn/ttscli/internal/app"
	"github.com/ppikrorngarn/ttscli/internal/cli"
)

var runApp = app.Run

var readBuildInfo = debug.ReadBuildInfo

// Build metadata injected at link time via ldflags.
// Values default to "dev"/"none"/"unknown" for local builds.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// buildVersion returns the build metadata, falling back to the module build
// info embedded by the Go toolchain (e.g. for "go install ...@latest", which
// does not pass ldflags).
func buildVersion() (v, c, d string) {
	v, c, d = version, commit, date
	if v != "dev" {
		return v, c, d
	}
	info, ok := readBuildInfo()
	if !ok {
		return v, c, d
	}
	if info.Main.Version != "" && info.Main.Version != "(devel)" {
		v = info.Main.Version
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			c = setting.Value
		case "vcs.time":
			d = setting.Value
		}
	}
	return v, c, d
}

func main() {
	os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr))
}

func runMain(args []string, stdout, stderr io.Writer) int {
	if hasVersionFlag(args) {
		v, c, d := buildVersion()
		fmt.Fprintf(stdout, "ttscli version=%s commit=%s date=%s\n", v, c, d)
		return 0
	}

	err := runApp(args, stdout, stderr)
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if errors.Is(err, app.ErrChecksFailed) {
		// Doctor already printed its FAIL summary; exit without a second message.
		return 1
	}
	fmt.Fprintln(stderr, "Error: "+err.Error())
	var usageErr *cli.UsageError
	if errors.As(err, &usageErr) {
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Run 'ttscli --help' for usage information.")
	}
	return 1
}

// hasVersionFlag reports whether the first argument requests version output.
// Only args[0] is inspected so that flag values like --text "--version" are
// passed through to the command instead of hijacking it.
func hasVersionFlag(args []string) bool {
	if len(args) == 0 {
		return false
	}
	arg := args[0]
	if arg == "--version" {
		return true
	}
	// Handle common shell forms like --version=true/false.
	if strings.HasPrefix(arg, "--version=") {
		return arg != "--version=false"
	}
	return false
}
