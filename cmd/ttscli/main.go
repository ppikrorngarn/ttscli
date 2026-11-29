package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/ppikrorngarn/ttscli/internal/app"
	"github.com/ppikrorngarn/ttscli/internal/cli"
)

var runApp = app.Run

// Build metadata injected at link time via ldflags.
// Values default to "dev"/"none"/"unknown" for local builds.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr))
}

func runMain(args []string, stdout, stderr io.Writer) int {
	if hasVersionFlag(args) {
		fmt.Fprintf(stdout, "ttscli version=%s commit=%s date=%s\n", version, commit, date)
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
