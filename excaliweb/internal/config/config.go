// Package config reads the user config file, kept outside the repo:
// ~/.config/excaliweb/config
//
//	# Folder to browse on startup (~ is expanded)
//	ROOT=~/Google Drive/My Drive/excalidraw
//
// Format: KEY=value lines; blank lines and # comments are ignored; values may be quoted.
package config

import (
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Root string // "" = not configured
}

// DefaultFile is ~/.config/excaliweb/config (on every OS, so docs stay simple).
func DefaultFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "excaliweb", "config")
}

// Load reads file; a missing or unreadable file gives an empty Config.
func Load(file, home string) Config {
	data, err := os.ReadFile(file)
	if err != nil {
		return Config{}
	}
	return Parse(string(data), home)
}

func Parse(text, home string) Config {
	values := map[string]string{}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw) // also strips a trailing \r
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		eq := strings.Index(line, "=")
		if eq < 0 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(line[:eq]))
		value := strings.TrimSpace(line[eq+1:])
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		values[key] = value
	}
	var c Config
	if root := values["ROOT"]; root != "" {
		c.Root = ExpandHome(root, home)
	}
	return c
}

// ExpandHome expands a leading ~ (or ~/, ~\) to home.
func ExpandHome(p, home string) string {
	switch {
	case p == "~":
		return home
	case strings.HasPrefix(p, "~/"), strings.HasPrefix(p, `~\`):
		return home + p[1:]
	}
	return p
}
