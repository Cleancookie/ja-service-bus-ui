// Package config persists connection profiles and, where the platform offers a
// real secret store, the connection strings that go with them.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/zalando/go-keyring"
)

const keyringService = "asb-pro"

// Profile is a saved namespace connection. The connection string is never
// stored in this struct's JSON form; it lives in the OS keyring, or - only if
// the user explicitly opts in on a machine without one - in Secret below.
type Profile struct {
	Name      string    `json:"name"`
	Namespace string    `json:"namespace"`
	LastUsed  time.Time `json:"lastUsed"`

	// SecretInFile records that this profile's connection string could not be
	// put in a keyring and is sitting in the config file in plain text. It is
	// surfaced in the UI rather than hidden, because it is a real exposure.
	SecretInFile bool `json:"secretInFile"`

	// Secret holds the connection string only when SecretInFile is true.
	Secret string `json:"secret,omitempty"`
}

type file struct {
	Profiles []Profile `json:"profiles"`
}

// Store owns the on-disk profile list. All methods are safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	path string

	// keyringOK caches whether the platform secret store actually works, which
	// is worth knowing once rather than discovering on every save. It is
	// commonly unavailable on headless Linux and under WSL.
	keyringOK  *bool
	keyringErr string
}

func NewStore() (*Store, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("cannot locate a config directory: %w", err)
	}
	dir = filepath.Join(dir, "asb-pro")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("cannot create %s: %w", dir, err)
	}
	return &Store{path: filepath.Join(dir, "profiles.json")}, nil
}

// KeyringAvailable reports whether secrets can be stored securely, probing once
// with a real write so the answer reflects the running system rather than the
// build target.
func (s *Store) KeyringAvailable() (bool, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.probeKeyringLocked()
}

func (s *Store) probeKeyringLocked() (bool, string) {
	if s.keyringOK != nil {
		return *s.keyringOK, s.keyringErr
	}

	const probeKey = "__asb_pro_probe__"
	ok := true
	reason := ""
	if err := keyring.Set(keyringService, probeKey, "probe"); err != nil {
		ok = false
		reason = err.Error()
	} else {
		_ = keyring.Delete(keyringService, probeKey)
	}

	s.keyringOK = &ok
	s.keyringErr = reason
	return ok, reason
}

func (s *Store) loadLocked() (*file, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return &file{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", s.path, err)
	}

	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s is corrupt: %w", s.path, err)
	}
	return &f, nil
}

func (s *Store) saveLocked(f *file) error {
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}

	// Write via a temp file so a crash mid-write cannot truncate the profiles.
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return fmt.Errorf("replacing %s: %w", s.path, err)
	}
	return nil
}

// List returns saved profiles, most recently used first. Secrets are stripped:
// callers that need one must ask for it by name.
func (s *Store) List() ([]Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.loadLocked()
	if err != nil {
		return nil, err
	}

	out := make([]Profile, 0, len(f.Profiles))
	for _, p := range f.Profiles {
		p.Secret = ""
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastUsed.After(out[j].LastUsed) })
	return out, nil
}

// Save stores a profile and its connection string. allowPlaintext must be true
// for the save to fall back to the config file when no keyring is available;
// otherwise the caller is told and can decide.
func (s *Store) Save(name, namespace, connString string, allowPlaintext bool) error {
	if name == "" {
		return errors.New("a profile needs a name")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.loadLocked()
	if err != nil {
		return err
	}

	profile := Profile{Name: name, Namespace: namespace, LastUsed: time.Now()}

	if ok, reason := s.probeKeyringLocked(); ok {
		if err := keyring.Set(keyringService, name, connString); err != nil {
			return fmt.Errorf("storing the secret in the keyring failed: %w", err)
		}
	} else {
		if !allowPlaintext {
			return fmt.Errorf("no OS keyring is available on this machine (%s) - saving would write the connection string to %s in plain text", reason, s.path)
		}
		profile.SecretInFile = true
		profile.Secret = connString
	}

	replaced := false
	for i, existing := range f.Profiles {
		if existing.Name == name {
			f.Profiles[i] = profile
			replaced = true
			break
		}
	}
	if !replaced {
		f.Profiles = append(f.Profiles, profile)
	}

	return s.saveLocked(f)
}

// Secret retrieves a saved connection string.
func (s *Store) Secret(name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.loadLocked()
	if err != nil {
		return "", err
	}

	for i, p := range f.Profiles {
		if p.Name != name {
			continue
		}
		if p.SecretInFile {
			f.Profiles[i].LastUsed = time.Now()
			_ = s.saveLocked(f)
			return p.Secret, nil
		}

		secret, err := keyring.Get(keyringService, name)
		if err != nil {
			return "", fmt.Errorf("could not read the secret for %q from the keyring: %w", name, err)
		}
		f.Profiles[i].LastUsed = time.Now()
		_ = s.saveLocked(f)
		return secret, nil
	}

	return "", fmt.Errorf("no saved profile named %q", name)
}

// Delete removes a profile and its secret.
func (s *Store) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	f, err := s.loadLocked()
	if err != nil {
		return err
	}

	kept := f.Profiles[:0]
	found := false
	for _, p := range f.Profiles {
		if p.Name == name {
			found = true
			if !p.SecretInFile {
				// A missing keyring entry is not a failure to delete.
				_ = keyring.Delete(keyringService, name)
			}
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		return fmt.Errorf("no saved profile named %q", name)
	}

	f.Profiles = kept
	return s.saveLocked(f)
}

// Path reports where profiles are stored, so the UI can tell the user rather
// than leaving them to guess.
func (s *Store) Path() string { return s.path }
