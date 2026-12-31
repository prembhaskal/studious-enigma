package store

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultDriveRoot finds the local Google Drive for desktop folder (no Drive API involved).
// Returns "" if none is found.
//
//   - macOS:   ~/Library/CloudStorage/GoogleDrive-<account>/My Drive
//   - Windows: <letter>:\My Drive (Drive mounts as a virtual drive), or ~\Google Drive\My Drive
//   - Linux:   ~/Google Drive/My Drive (no official client; e.g. rclone/google-drive-ocamlfuse mounts)
func DefaultDriveRoot(home string) string {
	// macOS: prefer the plain account folder over leftovers like
	// "GoogleDrive-x (16-08-24 10:09 AM)" from old installs.
	cloud := filepath.Join(home, "Library", "CloudStorage")
	names, _ := os.ReadDir(cloud)
	var candidates []string
	for _, de := range names {
		if strings.HasPrefix(de.Name(), "GoogleDrive-") {
			candidates = append(candidates, de.Name())
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		ka, kb := strings.Contains(a, " "), strings.Contains(b, " ")
		if ka != kb {
			return !ka
		}
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return a < b
	})
	for _, name := range candidates {
		if p := filepath.Join(cloud, name, "My Drive"); isDir(p) {
			return p
		}
	}

	// Windows drive letters.
	for l := 'G'; l <= 'Z'; l++ {
		if p := string(l) + `:\My Drive`; isWindowsPath(p) && isDir(p) {
			return p
		}
	}
	for l := 'D'; l < 'G'; l++ {
		if p := string(l) + `:\My Drive`; isWindowsPath(p) && isDir(p) {
			return p
		}
	}

	if p := filepath.Join(home, "Google Drive", "My Drive"); isDir(p) {
		return p
	}
	return ""
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

// isWindowsPath reports whether drive-letter paths mean anything on this OS.
func isWindowsPath(string) bool { return filepath.Separator == '\\' }
