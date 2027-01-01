package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"

	"calil-cli/internal/config"

	"golang.org/x/term"
)

const configUsage = `Usage:
  calil config set api-key    Register or update the API key
  calil config unset api-key  Remove the saved API key
  calil config status        Show whether an API key is configured
`

// Fail closed for non-terminal stdin, rather than falling back to an
// echoed prompt or accepting credentials in command-line arguments.
func readAPIKey() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("API key input requires an interactive terminal")
	}
	key, err := term.ReadPassword(fd)
	if err != nil {
		return "", errors.New("cannot read the API key")
	}
	return string(key), nil
}

func runConfig(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string, openStore func() (config.Store, error), readKey func() (string, error)) int {
	fail := func(err error) int {
		fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "-h" || args[0] == "help")) {
		fmt.Fprint(stdout, configUsage)
		return 0
	}
	if len(args) == 1 && args[0] == "status" {
		_, source, err := config.Resolve(getenv("CALIL_API_KEY"), openStore)
		if err != nil {
			return fail(err)
		}
		status := struct {
			Configured bool   `json:"api_key_configured"`
			Source     string `json:"source"`
		}{source != "none", source}
		if err := encode(stdout, status); err != nil {
			return fail(err)
		}
		return 0
	}
	if len(args) != 2 || args[1] != "api-key" || (args[0] != "set" && args[0] != "unset") {
		// Do not echo invalid arguments: a user might have passed a key.
		fmt.Fprintln(stderr, "Error: invalid config command. See calil config --help")
		return 2
	}
	store, err := openStore()
	if err != nil {
		return fail(err)
	}
	if args[0] == "unset" {
		if err := store.Unset(); err != nil {
			return fail(err)
		}
		fmt.Fprintln(stderr, "Saved API key removed.")
		return 0
	}
	fmt.Fprint(stderr, "Enter API key: ")
	key, err := readKey()
	fmt.Fprintln(stderr)
	if ctx.Err() != nil {
		return fail(ctx.Err())
	}
	if err != nil {
		return fail(err)
	}
	if err := store.Set(key); err != nil {
		return fail(err)
	}
	fmt.Fprintln(stderr, "API key saved successfully.")
	return 0
}
