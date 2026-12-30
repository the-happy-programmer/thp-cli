// Package config keeps the CLI's settings (default language, editor) and a little state
// (problems picked recently) in the thp config folder.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
)

// Dir is $XDG_CONFIG_HOME/thp, or ~/.config/thp.
func Dir() (string, error) {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "thp"), nil
}

// Settings are what `thp config set` changes.
type Settings struct {
	// Lang is the default language for next and pull, e.g. "go".
	Lang string `json:"lang,omitempty"`
	// Editor opens a problem folder after next and pull, e.g. "zed" or "code -n".
	Editor string `json:"editor,omitempty"`
}

// Keys lists the settings `thp config` knows, with a description of each.
var Keys = map[string]string{
	"lang":   "default language for thp next and thp pull (go, python, typescript, …)",
	"editor": "command that opens a problem folder after next and pull (zed, code, nvim, …)",
}

// SortedKeys returns Keys' names in order.
func SortedKeys() []string {
	keys := make([]string, 0, len(Keys))
	for k := range Keys {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Get returns a setting's value.
func (s *Settings) Get(key string) (string, error) {
	switch key {
	case "lang":
		return s.Lang, nil
	case "editor":
		return s.Editor, nil
	}
	return "", unknownKey(key)
}

// Set changes a setting. An empty value clears it.
func (s *Settings) Set(key, value string) error {
	switch key {
	case "lang":
		s.Lang = value
	case "editor":
		s.Editor = value
	default:
		return unknownKey(key)
	}
	return nil
}

func unknownKey(key string) error {
	return fmt.Errorf("unknown setting %q (known: lang, editor)", key)
}

// State is what the CLI remembers between runs, not set by hand.
type State struct {
	// Recent holds the slugs `thp next` picked lately, newest last, so it doesn't repeat itself.
	Recent []string `json:"recent,omitempty"`
}

// maxRecent is how many recent picks `thp next` avoids.
const maxRecent = 10

// Remember adds slug to Recent, keeping the newest maxRecent.
func (s *State) Remember(slug string) {
	kept := s.Recent[:0]
	for _, r := range s.Recent {
		if r != slug {
			kept = append(kept, r)
		}
	}
	kept = append(kept, slug)
	if len(kept) > maxRecent {
		kept = kept[len(kept)-maxRecent:]
	}
	s.Recent = kept
}

// Files reads and writes settings and state in one folder.
type Files struct{ Dir string }

func (f Files) settingsPath() string { return filepath.Join(f.Dir, "config.json") }
func (f Files) statePath() string    { return filepath.Join(f.Dir, "state.json") }

// LoadSettings returns the saved settings, or empty ones.
func (f Files) LoadSettings() (*Settings, error) {
	var s Settings
	return &s, readJSON(f.settingsPath(), &s)
}

// SaveSettings writes the settings.
func (f Files) SaveSettings(s *Settings) error { return writeJSON(f.settingsPath(), s) }

// LoadState returns the saved state, or an empty one.
func (f Files) LoadState() (*State, error) {
	var s State
	return &s, readJSON(f.statePath(), &s)
}

// SaveState writes the state.
func (f Files) SaveState(s *State) error { return writeJSON(f.statePath(), s) }

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o600)
}
