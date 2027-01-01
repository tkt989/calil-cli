package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSetLoadUpdateUnset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calil-cli", "config.json")
	store := New(path)
	if got, err := store.Load(); err != nil || got != "" {
		t.Fatalf("missing config: %v", err)
	}
	if err := store.Set("  first-key  "); err != nil {
		t.Fatal(err)
	}
	if got, err := New(path).Load(); err != nil || got != "first-key" {
		t.Fatal("saved key was not read")
	}
	if runtime.GOOS != "windows" {
		for p, want := range map[string]os.FileMode{path: 0600, filepath.Dir(path): 0700} {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != want {
				t.Fatalf("mode = %o, want %o", info.Mode().Perm(), want)
			}
		}
	}
	if err := store.Set("second-key"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Load(); err != nil || got != "second-key" {
		t.Fatal("key was not updated")
	}
	if err := store.Set("  "); err == nil {
		t.Fatal("empty key accepted")
	}
	if err := store.Unset(); err != nil {
		t.Fatal(err)
	}
	if err := store.Unset(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("config file still exists")
	}
}

func TestResolvePrecedence(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "calil-cli", "config.json"))
	open := func() (Store, error) { return store, nil }
	key, source, err := Resolve("", open)
	if err != nil || key != "" || source != "none" {
		t.Fatal("expected no key")
	}
	if err := store.Set("file-key"); err != nil {
		t.Fatal(err)
	}
	key, source, err = Resolve("  ", open)
	if err != nil || key != "file-key" || source != "config" {
		t.Fatal("expected config key")
	}
	key, source, err = Resolve("env-key", func() (Store, error) {
		t.Fatal("environment key should bypass the config")
		return Store{}, nil
	})
	if err != nil || key != "env-key" || source != "env" {
		t.Fatal("expected env key")
	}
}

func TestMalformedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calil-cli", "config.json")
	store := New(path)
	if err := store.Set("valid-key"); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"not-json", "null", "{\"api_key\":123}", "{\"api_key\":\"bad key\"}"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Load(); err == nil {
			t.Fatal("malformed config accepted")
		}
		if err := store.Set("new-key"); err == nil {
			t.Fatal("malformed config was overwritten")
		}
	}
	if err := store.Unset(); err != nil {
		t.Fatal(err)
	}
}

func TestInsecureConfigPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes are not available")
	}
	path := filepath.Join(t.TempDir(), "calil-cli", "config.json")
	store := New(path)
	if err := store.Set("key"); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(); err == nil {
		t.Fatal("insecure config accepted")
	}
}

func TestRejectOversizedConfig(t *testing.T) {
	store := New(filepath.Join(t.TempDir(), "calil-cli", "config.json"))
	if err := store.Set("old-key"); err != nil {
		t.Fatal(err)
	}
	// The input itself fits a scanner token but the encoded JSON does not.
	if err := store.Set(strings.Repeat("x", maxConfigSize-1)); err == nil {
		t.Fatal("oversized config accepted")
	}
	if got, err := store.Load(); err != nil || got != "old-key" {
		t.Fatal("oversized input replaced the saved key")
	}
}
