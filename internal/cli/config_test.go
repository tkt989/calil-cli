package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"calil-cli/internal/config"
)

func TestConfigLifecycleAndSavedKey(t *testing.T) {
	store := config.New(filepath.Join(t.TempDir(), "calil-cli", "config.json"))
	open := func() (config.Store, error) { return store, nil }
	env := ""
	getenv := func(string) string { return env }
	var out, stderr bytes.Buffer
	var usedKey string
	makeAPI := func(key string) (API, error) {
		usedKey = key
		return sampleAPI{}, nil
	}
	invoke := func(args ...string) int {
		out.Reset()
		stderr.Reset()
		code := run(context.Background(), args, strings.NewReader("secret-test-key\n"), &out, &stderr, getenv, open, makeAPI)
		if strings.Contains(out.String(), "secret-test-key") || strings.Contains(stderr.String(), "secret-test-key") {
			t.Fatal("credential exposed")
		}
		return code
	}
	checkStatus := func(wantConfigured bool, wantSource string) {
		t.Helper()
		if code := invoke("config", "status"); code != 0 {
			t.Fatal("config status failed", code)
		}
		var status struct {
			Configured bool   `json:"api_key_configured"`
			Source     string `json:"source"`
		}
		if err := json.Unmarshal(out.Bytes(), &status); err != nil || status.Configured != wantConfigured || status.Source != wantSource {
			t.Fatalf("unexpected config status: %s", out.String())
		}
	}
	checkStatus(false, "none")
	if code := invoke("config", "set", "api-key"); code != 0 || out.Len() != 0 {
		t.Fatalf("set failed, exit=%d", code)
	}
	checkStatus(true, "config")
	if code := invoke("libraries", "--pref", "長崎県"); code != 0 || usedKey != "secret-test-key" {
		t.Fatal("library command did not use the saved key")
	}
	if code := invoke("search", "9784101010014", "--pref", "長崎県"); code != 0 || usedKey != "secret-test-key" {
		t.Fatal("search command did not use the saved key")
	}
	env = "override-key"
	checkStatus(true, "env")
	if code := invoke("libraries", "--pref", "長崎県"); code != 0 || usedKey != env {
		t.Fatal("environment key did not override config")
	}
	if code := invoke("config", "unset", "api-key"); code != 0 {
		t.Fatal("unset failed")
	}
	checkStatus(true, "env")
	env = ""
	checkStatus(false, "none")
	if code := invoke("libraries", "--pref", "長崎県"); code != 1 {
		t.Fatal("expected missing key error")
	}
	if code := invoke("config", "set", "api-key", "secret-test-key"); code != 2 {
		t.Fatal("accepted key in CLI argument")
	}
}

func TestConfigSetInput(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input string
		want  string
		code  int
	}{
		{"line", "new-key\n", "new-key", 0},
		{"EOF without newline", "new-key", "new-key", 0},
		{"CRLF", "new-key\r\n", "new-key", 0},
		{"first line only", "new-key\nignored\n", "new-key", 0},
		{"empty line", "\n", "old-key", 1},
		{"empty stdin", "", "old-key", 1},
		{"whitespace only", "  \n", "old-key", 1},
		{"oversized input", strings.Repeat("X", 64*1024), "old-key", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := config.New(filepath.Join(t.TempDir(), "calil-cli", "config.json"))
			if err := store.Set("old-key"); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			code := runConfig(context.Background(), []string{"set", "api-key"}, strings.NewReader(tc.input), &out, &stderr, func(string) string { return "" }, func() (config.Store, error) { return store, nil })
			if code != tc.code {
				t.Fatalf("exit code = %d, want %d", code, tc.code)
			}
			if got, err := store.Load(); err != nil || got != tc.want {
				t.Fatal("unexpected saved key")
			}
			if out.Len() != 0 || strings.Contains(stderr.String(), "new-key") || strings.Contains(stderr.String(), "old-key") {
				t.Fatal("key must not be printed by the CLI")
			}
		})
	}
}

type failingInput struct{ partial string }

func (r failingInput) Read(p []byte) (int, error) {
	return copy(p, r.partial), errors.New("input failed")
}

func TestConfigInputError(t *testing.T) {
	store := config.New(filepath.Join(t.TempDir(), "calil-cli", "config.json"))
	if err := store.Set("old-key"); err != nil {
		t.Fatal(err)
	}
	for _, input := range []failingInput{{}, {partial: "partial-key"}} {
		var out, stderr bytes.Buffer
		code := runConfig(context.Background(), []string{"set", "api-key"}, input, &out, &stderr, func(string) string { return "" }, func() (config.Store, error) { return store, nil })
		if code != 1 {
			t.Fatalf("exit code = %d, want 1", code)
		}
		if got, err := store.Load(); err != nil || got != "old-key" {
			t.Fatal("failed input must not replace the saved key")
		}
	}
}
