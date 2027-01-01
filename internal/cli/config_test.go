package cli

import (
	"bytes"
	"context"
	"encoding/json"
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
	readKey := func() (string, error) { return "secret-test-key", nil }
	invoke := func(args ...string) int {
		out.Reset()
		stderr.Reset()
		code := run(context.Background(), args, &out, &stderr, getenv, open, readKey, makeAPI)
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
