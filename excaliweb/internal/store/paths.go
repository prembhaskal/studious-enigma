package store

import (
	"runtime"
	"strings"
)

// Windows and macOS default to case-insensitive file systems.
func caseInsensitive() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

func samePath(a, b string) bool {
	if caseInsensitive() {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func hasPrefixFold(s, prefix string) bool {
	if caseInsensitive() {
		return len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix)
	}
	return strings.HasPrefix(s, prefix)
}
