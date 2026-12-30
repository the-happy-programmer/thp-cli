// Package credentials keeps the CLI's access token: in the OS keychain when there is one,
// otherwise in ~/.config/thp/credentials with permissions 0600.
//
// Tokens are stored per host, so signing in to a local dev server doesn't replace the token
// for thehappyprogrammer.com.
package credentials

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zalando/go-keyring"

	"github.com/the-happy-programmer/thp-cli/internal/config"
)

const service = "thp"

// ErrNotFound means there is no stored token for the host.
var ErrNotFound = errors.New("not logged in")

// Keyring is the part of zalando/go-keyring the store uses, so tests can swap it.
type Keyring interface {
	Set(service, user, password string) error
	Get(service, user string) (string, error)
	Delete(service, user string) error
}

type systemKeyring struct{}

func (systemKeyring) Set(s, u, p string) error        { return keyring.Set(s, u, p) }
func (systemKeyring) Get(s, u string) (string, error) { return keyring.Get(s, u) }
func (systemKeyring) Delete(s, u string) error        { return keyring.Delete(s, u) }

// Store saves tokens in Keyring, falling back to the file at Path.
type Store struct {
	Keyring Keyring
	Path    string
}

// Location says where Save put the token.
type Location int

const (
	InKeyring Location = iota
	InFile
)

// Default uses the OS keychain and the credentials file in the thp config folder
// ($XDG_CONFIG_HOME/thp, ~/.config/thp by default).
func Default() (*Store, error) {
	dir, err := config.Dir()
	if err != nil {
		return nil, err
	}
	return &Store{Keyring: systemKeyring{}, Path: filepath.Join(dir, "credentials")}, nil
}

// Save stores the token for host and reports where it went.
func (s *Store) Save(host, token string) (Location, error) {
	if s.Keyring != nil && s.Keyring.Set(service, host, token) == nil {
		// Don't leave an older copy in the file to be read later.
		_ = s.removeFromFile(host)
		return InKeyring, nil
	}
	tokens, err := s.readFile()
	if err != nil {
		return InFile, err
	}
	tokens[host] = token
	return InFile, s.writeFile(tokens)
}

// Load returns the token for host, or ErrNotFound.
func (s *Store) Load(host string) (string, error) {
	if s.Keyring != nil {
		if token, err := s.Keyring.Get(service, host); err == nil && token != "" {
			return token, nil
		}
	}
	tokens, err := s.readFile()
	if err != nil {
		return "", err
	}
	if token := tokens[host]; token != "" {
		return token, nil
	}
	return "", ErrNotFound
}

// Delete removes the token for host from both the keychain and the file.
func (s *Store) Delete(host string) error {
	if s.Keyring != nil {
		// Not found, or no keychain on this machine, is fine: then the token, if any, is in the file.
		_ = s.Keyring.Delete(service, host)
	}
	return s.removeFromFile(host)
}

type fileFormat struct {
	Tokens map[string]string `json:"tokens"`
}

func (s *Store) readFile() (map[string]string, error) {
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var f fileFormat
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	if f.Tokens == nil {
		f.Tokens = map[string]string{}
	}
	return f.Tokens, nil
}

func (s *Store) writeFile(tokens map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fileFormat{Tokens: tokens}, "", "  ")
	if err != nil {
		return err
	}
	// Write a 0600 temp file and rename it over, so the token is never readable by others,
	// not even for a moment, and a crash can't leave a half-written file.
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".credentials-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), s.Path)
}

func (s *Store) removeFromFile(host string) error {
	tokens, err := s.readFile()
	if err != nil {
		return err
	}
	if _, ok := tokens[host]; !ok {
		return nil
	}
	delete(tokens, host)
	if len(tokens) == 0 {
		return os.Remove(s.Path)
	}
	return s.writeFile(tokens)
}
