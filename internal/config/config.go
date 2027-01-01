// Package config stores the user's API key in their OS-specific config directory.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"
)

const maxConfigSize = 64 * 1024

type Store struct {
	path string
}

type settings struct {
	APIKey string `json:"api_key"`
}

func Default() (Store, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return Store{}, errors.New("cannot locate the user config directory")
	}
	return New(filepath.Join(root, "calil-cli", "config.json")), nil
}

// New allows tests to use an isolated config file.
func New(path string) Store {
	return Store{path: path}
}

func validateKey(key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsFunc(key, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) {
		return "", errors.New("invalid or empty API key")
	}
	return key, nil
}

func (s Store) checkDir(create bool) error {
	dir := filepath.Dir(s.path)
	if create {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return errors.New("cannot create the config directory")
		}
	}
	info, err := os.Lstat(dir)
	if !create && os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.IsDir() {
		return errors.New("config directory is not a regular directory")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0700 {
		if create {
			if err := os.Chmod(dir, 0700); err != nil {
				return errors.New("cannot protect the config directory")
			}
		} else if info.Mode().Perm()&0077 != 0 {
			return errors.New("config directory is accessible by other users")
		}
	}
	return nil
}

// Load returns an empty key for a missing file. Invalid or insecure files
// produce generic errors that do not include their contents.
func (s Store) Load() (string, error) {
	if err := s.checkDir(false); err != nil {
		return "", err
	}
	info, err := os.Lstat(s.path)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("config is not a regular file")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return "", errors.New("config file is accessible by other users")
	}
	if info.Size() > maxConfigSize {
		return "", errors.New("config file is too large")
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return "", errors.New("cannot read the config file")
	}
	var cfg *settings
	if json.Unmarshal(data, &cfg) != nil || cfg == nil {
		return "", errors.New("invalid config file; use calil config unset api-key to reset it")
	}
	if cfg.APIKey == "" {
		return "", nil
	}
	key, err := validateKey(cfg.APIKey)
	if err != nil {
		return "", errors.New("invalid API key in config file")
	}
	return key, nil
}

func (s Store) Set(key string) error {
	key, err := validateKey(key)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings{APIKey: key}, "", "  ")
	if err != nil {
		return errors.New("cannot encode the config")
	}
	data = append(data, '\n')
	if len(data) > maxConfigSize {
		return errors.New("config file is too large")
	}
	if err := s.checkDir(true); err != nil {
		return err
	}
	// Do not silently replace an invalid or unsafe existing config.
	if _, err := s.Load(); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".config-*")
	if err != nil {
		return errors.New("cannot create the config file")
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err != nil {
		tmp.Close()
		return errors.New("cannot write the config file")
	}
	if err = tmp.Sync(); err != nil {
		tmp.Close()
		return errors.New("cannot sync the config file")
	}
	if err = tmp.Close(); err != nil {
		return errors.New("cannot close the config file")
	}
	if err = os.Rename(tmp.Name(), s.path); err != nil {
		return errors.New("cannot replace the config file")
	}
	return nil
}

// Unset is idempotent and also lets the user recover from malformed JSON.
// The config contains only the API key, so remove the file itself.
func (s Store) Unset() error {
	if err := s.checkDir(false); err != nil {
		return err
	}
	info, err := os.Lstat(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("config is not a regular file")
	}
	if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
		return errors.New("cannot remove the config file")
	}
	return nil
}

// Resolve gives the environment variable precedence without reading the
// config file when the environment variable is set.
func Resolve(envKey string, openStore func() (Store, error)) (key, source string, err error) {
	if key := strings.TrimSpace(envKey); key != "" {
		return key, "env", nil
	}
	store, err := openStore()
	if err != nil {
		return "", "", err
	}
	key, err = store.Load()
	if err != nil {
		return "", "", err
	}
	if key == "" {
		return "", "none", nil
	}
	return key, "config", nil
}
