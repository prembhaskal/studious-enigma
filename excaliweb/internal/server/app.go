package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"excaliweb/internal/config"
	"excaliweb/internal/settings"
	"excaliweb/internal/store"
)

// App is the server-side state: the current root folder, settings and the pending
// "open this diagram" request from the command line.
type App struct {
	Settings *settings.Settings
	Home     string

	mu          sync.Mutex
	store       *store.Store
	pendingOpen string // relative path to open once the UI asks for state
}

func NewApp(s *settings.Settings, home string) *App {
	a := &App{Settings: s, Home: home}
	if root := s.StartupRoot(); root != "" {
		a.setRootLocked(root, false)
	}
	return a
}

func (a *App) Store() *store.Store {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.store
}

func (a *App) setRootLocked(root string, persist bool) {
	a.store = store.New(root, a.Settings.BackupDir())
	if persist {
		a.Settings.SetRoot(a.store.Root)
	}
}

// SetRoot switches the folder being browsed. The folder must exist.
func (a *App) SetRoot(path string) (string, error) {
	path = config.ExpandHome(strings.TrimSpace(path), a.Home)
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(abs); err != nil || !info.IsDir() {
		return "", fmt.Errorf("Folder does not exist: %s", path)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.setRootLocked(abs, true)
	return a.store.Root, nil
}

// Open handles paths from the command line: a folder becomes the root; a diagram is
// opened (switching the root to its folder if it's outside the current one).
func (a *App) Open(paths []string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			continue
		}
		if info.IsDir() {
			a.setRootLocked(abs, true)
			a.pendingOpen = ""
		} else if strings.EqualFold(filepath.Ext(abs), ".excalidraw") {
			if a.store == nil {
				a.setRootLocked(filepath.Dir(abs), true)
			} else if _, ok := a.store.RelativePath(abs); !ok {
				a.setRootLocked(filepath.Dir(abs), true)
			}
			a.pendingOpen, _ = a.store.RelativePath(abs)
		}
	}
}

// State is what the UI asks for on load.
func (a *App) State() map[string]any {
	a.mu.Lock()
	st, pending := a.store, a.pendingOpen
	a.pendingOpen = ""
	a.mu.Unlock()

	recent := []string{}
	if st != nil {
		for _, abs := range a.Settings.Recent() {
			if _, err := os.Stat(abs); err != nil {
				continue
			}
			if rel, ok := st.RelativePath(abs); ok {
				recent = append(recent, rel)
			}
		}
	}
	var root, open any
	if st != nil {
		root = st.Root
	}
	if pending != "" {
		open = pending
	}
	return map[string]any{
		"root": root, "recent": recent, "pendingOpen": open, "pngOnSave": a.Settings.PNGOnSave(),
	}
}
