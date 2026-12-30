package credentials

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/zalando/go-keyring"
)

// memKeyring is a working keychain; brokenKeyring is a machine without one.
type memKeyring map[string]string

func (m memKeyring) Set(s, u, p string) error { m[s+"/"+u] = p; return nil }
func (m memKeyring) Get(s, u string) (string, error) {
	if p, ok := m[s+"/"+u]; ok {
		return p, nil
	}
	return "", keyring.ErrNotFound
}
func (m memKeyring) Delete(s, u string) error { delete(m, s+"/"+u); return nil }

type brokenKeyring struct{}

var errNoKeychain = errors.New("no keychain")

func (brokenKeyring) Set(string, string, string) error   { return errNoKeychain }
func (brokenKeyring) Get(string, string) (string, error) { return "", errNoKeychain }
func (brokenKeyring) Delete(string, string) error        { return errNoKeychain }

func TestKeyringRoundTrip(t *testing.T) {
	s := &Store{Keyring: memKeyring{}, Path: filepath.Join(t.TempDir(), "thp", "credentials")}
	where, err := s.Save("thehappyprogrammer.com", "tok")
	if err != nil || where != InKeyring {
		t.Fatalf("Save = %v, %v", where, err)
	}
	if _, err := os.Stat(s.Path); !os.IsNotExist(err) {
		t.Error("token was written to the file even though the keychain worked")
	}
	if got, _ := s.Load("thehappyprogrammer.com"); got != "tok" {
		t.Errorf("Load = %q", got)
	}
	if err := s.Delete("thehappyprogrammer.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load("thehappyprogrammer.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after Delete, Load err = %v", err)
	}
}

func TestFileFallback(t *testing.T) {
	s := &Store{Keyring: brokenKeyring{}, Path: filepath.Join(t.TempDir(), "thp", "credentials")}
	where, err := s.Save("thehappyprogrammer.com", "tok")
	if err != nil || where != InFile {
		t.Fatalf("Save = %v, %v", where, err)
	}
	if _, err := s.Save("localhost:3000", "dev"); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	// Windows has no Unix permission bits (Go reports 0666 there); the file is protected by the
	// user profile's ACL instead.
	if perm := info.Mode().Perm(); runtime.GOOS != "windows" && perm != 0o600 {
		t.Errorf("file permissions = %o, want 600", perm)
	}

	if got, _ := s.Load("thehappyprogrammer.com"); got != "tok" {
		t.Errorf("Load = %q", got)
	}
	if got, _ := s.Load("localhost:3000"); got != "dev" {
		t.Errorf("Load(localhost) = %q", got)
	}

	if err := s.Delete("localhost:3000"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Load("thehappyprogrammer.com"); got != "tok" {
		t.Error("deleting one host removed the other")
	}
	if err := s.Delete("thehappyprogrammer.com"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Path); !os.IsNotExist(err) {
		t.Error("empty credentials file was left behind")
	}
}
