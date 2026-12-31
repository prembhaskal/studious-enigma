// Package settings persists app preferences (last root, PNG-on-save, recent files)
// as JSON in the support dir, and resolves the startup folder.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"excaliweb/internal/config"
	"excaliweb/internal/store"
)

type Settings struct {
	dir  string
	home string

	mu   sync.Mutex
	data data
}

type data struct {
	Root      string   `json:"root,omitempty"`
	PNGOnSave bool     `json:"pngOnSave"`
	Recent    []string `json:"recent,omitempty"` // absolute paths, newest first
}

// SupportDir is where settings, the library and backups live.
// EXCALIWEB_SUPPORT_DIR overrides it (tests); otherwise <user config dir>/excaliweb.
func SupportDir() (string, error) {
	if d := os.Getenv("EXCALIWEB_SUPPORT_DIR"); d != "" {
		return d, os.MkdirAll(d, 0o755)
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	d := filepath.Join(base, "excaliweb")
	return d, os.MkdirAll(d, 0o755)
}

func Load(supportDir, home string) *Settings {
	s := &Settings{dir: supportDir, home: home}
	if b, err := os.ReadFile(s.file()); err == nil {
		_ = json.Unmarshal(b, &s.data)
	}
	return s
}

func (s *Settings) file() string        { return filepath.Join(s.dir, "settings.json") }
func (s *Settings) BackupDir() string   { return filepath.Join(s.dir, "backups") }
func (s *Settings) LibraryFile() string { return filepath.Join(s.dir, "library.excalidrawlib") }

// StartupRoot: EXCALIWEB_ROOT (tests) > ROOT in ~/.config/excaliweb/config
// > last folder chosen in the app > Google Drive's "My Drive". "" if none.
func (s *Settings) StartupRoot() string {
	if env := os.Getenv("EXCALIWEB_ROOT"); env != "" {
		return env
	}
	if c := config.Load(config.DefaultFile(), s.home); c.Root != "" {
		return c.Root
	}
	s.mu.Lock()
	saved := s.data.Root
	s.mu.Unlock()
	if saved != "" {
		if info, err := os.Stat(saved); err == nil && info.IsDir() {
			return saved
		}
	}
	return store.DefaultDriveRoot(s.home)
}

func (s *Settings) SetRoot(root string) { s.update(func(d *data) { d.Root = root }) }

func (s *Settings) PNGOnSave() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.PNGOnSave
}

func (s *Settings) SetPNGOnSave(v bool) { s.update(func(d *data) { d.PNGOnSave = v }) }

func (s *Settings) Recent() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.data.Recent...)
}

func (s *Settings) NoteRecent(abs string) {
	s.update(func(d *data) {
		recent := []string{abs}
		for _, r := range d.Recent {
			if r != abs {
				recent = append(recent, r)
			}
		}
		if len(recent) > 20 {
			recent = recent[:20]
		}
		d.Recent = recent
	})
}

func (s *Settings) update(f func(*data)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.data)
	if b, err := json.MarshalIndent(s.data, "", "  "); err == nil {
		_ = os.WriteFile(s.file(), b, 0o644) // preferences only; best effort
	}
}
