package app

import (
	"context"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"golang.org/x/term"

	"github.com/ppikrorngarn/ttscli/internal/cli"
	"github.com/ppikrorngarn/ttscli/internal/config"
	"github.com/ppikrorngarn/ttscli/internal/player"
	"github.com/ppikrorngarn/ttscli/internal/tts"
)

const setupSoundCheckText = "Setup complete. This is a sound check from ttscli."

var (
	parseArgs                      = cli.ParseArgs
	lookupEnv                      = os.Getenv
	currentGOOS                    = func() string { return runtime.GOOS }
	lookPathCmd                    = exec.LookPath
	newProvider                    = newProviderImpl
	lookupSpec                     = tts.Lookup
	providerNames                  = tts.Names
	defaultProviderName            = tts.DefaultName
	validateProviderName           = tts.ValidateName
	loadConfig                     = config.LoadConfig
	configExists                   = config.Exists
	saveConfig                     = config.SaveConfig
	getProfile                     = config.GetProfile
	printVoices                    = printVoicesImpl
	writeFile                      = os.WriteFile
	playAudio                      = player.PlayAudio
	setupInput           io.Reader = os.Stdin
	readPassword                   = readPasswordImpl
	newAppCtx                      = func() (context.Context, context.CancelFunc) {
		return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	}
)

func readPasswordImpl() ([]byte, error) {
	return term.ReadPassword(int(os.Stdin.Fd()))
}

func newProviderImpl(profile config.Profile) (tts.Provider, error) {
	return tts.NewProvider(profile.Provider, profile.Credentials)
}
