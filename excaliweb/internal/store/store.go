// Package store does all reads and writes inside one root folder (typically the
// local Google Drive mirror), with the safety rules described on Save.
package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

var (
	ErrNotAScene = errors.New("Refusing to write: content is not an Excalidraw scene")
	ErrNotAPNG   = errors.New("Refusing to write: content is not a PNG")
)

func errBadPath(p string) error    { return fmt.Errorf("Invalid path: %s", p) }
func errNotDiagram(p string) error { return fmt.Errorf("Not an .excalidraw file: %s", p) }
func errMissingFolder(p string) error {
	return fmt.Errorf("Folder does not exist: %s", p)
}
func errVerify(p string) error {
	return fmt.Errorf("Wrote %s but read back different bytes; the previous version is in the backups folder", p)
}

// MissingFolderError is returned when the parent folder of a save target doesn't exist.
type MissingFolderError struct{ Folder string }

func (e MissingFolderError) Error() string { return errMissingFolder(e.Folder).Error() }

const diagramExt = ".excalidraw"

// Entry is a folder or diagram directly inside a listed folder.
type Entry struct {
	Name     string
	Path     string // relative to root, "/"-separated
	IsDir    bool
	Modified time.Time
}

// SaveStatus is the outcome class of Save.
type SaveStatus string

const (
	Saved             SaveStatus = "saved"
	Conflict          SaveStatus = "conflict"
	NeedsConfirmation SaveStatus = "needsConfirmation"
)

// SaveResult is the outcome of Save.
type SaveResult struct {
	Status SaveStatus
	// Saved: fingerprint of the new bytes. Conflict: fingerprint of what is on disk ("" = gone).
	Fingerprint string
	Backup      string   // Saved: absolute path of the replaced version's backup, "" if none
	Problems    []string // NeedsConfirmation
}

type Store struct {
	Root              string // absolute, cleaned
	BackupRoot        string
	MaxBackupsPerFile int
}

func New(root, backupRoot string) *Store {
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return &Store{Root: filepath.Clean(abs), BackupRoot: backupRoot, MaxBackupsPerFile: 20}
}

func Fingerprint(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Resolve maps a root-relative "/"-separated path ("" = root) to an absolute path,
// rejecting anything that could escape the root.
func (s *Store) Resolve(rel string) (string, error) {
	if rel == "" {
		return s.Root, nil
	}
	if strings.HasPrefix(rel, "/") || strings.ContainsAny(rel, "\\\x00") {
		return "", errBadPath(rel)
	}
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if p == "" || p == "." || p == ".." || strings.Contains(p, ":") {
			return "", errBadPath(rel)
		}
	}
	return filepath.Join(append([]string{s.Root}, parts...)...), nil
}

// RelativePath returns the root-relative path of abs, or ok=false if it is outside the root.
func (s *Store) RelativePath(abs string) (string, bool) {
	base, p := realPath(s.Root), realPath(abs)
	if samePath(p, base) {
		return "", true
	}
	prefix := base + string(filepath.Separator)
	if !hasPrefixFold(p, prefix) {
		return "", false
	}
	return filepath.ToSlash(p[len(prefix):]), true
}

// realPath makes p absolute and resolves symlinks in its longest existing prefix, so
// paths that don't exist yet compare correctly (e.g. macOS /var -> /private/var).
func realPath(p string) string {
	p, err := filepath.Abs(p)
	if err != nil {
		return filepath.Clean(p)
	}
	rest := ""
	for cur := p; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// List returns the sub-folders and .excalidraw files directly inside rel, folders first.
func (s *Store) List(rel string) ([]Entry, error) {
	dir, err := s.Resolve(rel)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	entries := []Entry{}
	for _, de := range des {
		name := de.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		// Stat follows symlinks (Drive shortcuts can show up as links).
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = rel + "/" + name
		}
		switch {
		case info.IsDir():
			entries = append(entries, Entry{name, childRel, true, info.ModTime()})
		case strings.HasSuffix(strings.ToLower(name), diagramExt):
			entries = append(entries, Entry{name, childRel, false, info.ModTime()})
		}
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return naturalLess(a.Name, b.Name)
	})
	return entries, nil
}

func (s *Store) Read(rel string) ([]byte, string, error) {
	p, err := s.Resolve(rel)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return nil, "", err
	}
	return data, Fingerprint(data), nil
}

// Fingerprint returns the sha256 of the file's current bytes, or "" if it doesn't exist.
func (s *Store) Fingerprint(rel string) (string, error) {
	p, err := s.Resolve(rel)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	_, fp, err := s.Read(rel)
	return fp, err
}

func (s *Store) Exists(rel string) (bool, error) {
	p, err := s.Resolve(rel)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	return err == nil, nil
}

// SaveOptions controls Save. Expected is the fingerprint the editor loaded
// ("" = creating a new file).
type SaveOptions struct {
	Expected      string
	Force         bool
	AllowDataLoss bool
}

// Save writes a diagram. Safety rules:
//   - content must parse as an Excalidraw scene,
//   - the file must still be the version the editor loaded (sha256), unless forced,
//   - obviously destructive saves (emptying a diagram, dropping image data) need confirmation,
//   - the previous version is copied to a local backup folder (outside the synced root),
//   - the new bytes go to a temp file, are fsynced, then renamed over the target,
//   - the result is read back and compared.
func (s *Store) Save(rel string, data []byte, opt SaveOptions) (SaveResult, error) {
	if !strings.HasSuffix(strings.ToLower(rel), diagramExt) {
		return SaveResult{}, errNotDiagram(rel)
	}
	newScene, err := ValidateScene(data)
	if err != nil {
		return SaveResult{}, err
	}
	p, err := s.Resolve(rel)
	if err != nil {
		return SaveResult{}, err
	}
	if err := requireParent(p, rel); err != nil {
		return SaveResult{}, err
	}

	var backup string
	existing, err := os.ReadFile(p)
	switch {
	case err == nil:
		current := Fingerprint(existing)
		if current != opt.Expected && !opt.Force {
			return SaveResult{Status: Conflict, Fingerprint: current}, nil
		}
		if !opt.AllowDataLoss {
			if oldScene, err := ValidateScene(existing); err == nil {
				if problems := LossProblems(oldScene, newScene); len(problems) > 0 {
					return SaveResult{Status: NeedsConfirmation, Problems: problems}, nil
				}
			}
		}
		if bytes.Equal(existing, data) {
			return SaveResult{Status: Saved, Fingerprint: current}, nil
		}
		if backup, err = s.makeBackup(existing, rel); err != nil {
			return SaveResult{}, err
		}
	case errors.Is(err, os.ErrNotExist):
		if opt.Expected != "" && !opt.Force {
			return SaveResult{Status: Conflict}, nil
		}
	default:
		return SaveResult{}, err
	}

	if err := atomicWrite(p, data); err != nil {
		return SaveResult{}, err
	}
	if back, err := os.ReadFile(p); err != nil || !bytes.Equal(back, data) {
		return SaveResult{}, errVerify(rel)
	}
	return SaveResult{Status: Saved, Fingerprint: Fingerprint(data), Backup: backup}, nil
}

var pngMagic = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}

// WritePNG writes <name>.png next to <name>.excalidraw and returns the PNG's relative path.
func (s *Store) WritePNG(besides string, png []byte) (string, error) {
	if !strings.HasSuffix(strings.ToLower(besides), diagramExt) {
		return "", errNotDiagram(besides)
	}
	if !bytes.HasPrefix(png, pngMagic) {
		return "", ErrNotAPNG
	}
	pngRel := besides[:len(besides)-len(diagramExt)] + ".png"
	p, err := s.Resolve(pngRel)
	if err != nil {
		return "", err
	}
	if err := requireParent(p, pngRel); err != nil {
		return "", err
	}
	return pngRel, atomicWrite(p, png)
}

func requireParent(p, rel string) error {
	if info, err := os.Stat(filepath.Dir(p)); err != nil || !info.IsDir() {
		dir := path.Dir(rel)
		if dir == "." {
			dir = ""
		}
		return MissingFolderError{dir}
	}
	return nil
}

// atomicWrite writes data to a temp file in the target's folder (same volume, so the
// rename is atomic), fsyncs it, then renames it over the target.
func atomicWrite(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), ".excaliweb-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		cleanup()
		return err
	}
	return nil
}

// makeBackup copies the version about to be replaced to
// <backupRoot>/<rel>/<timestamp>.excalidraw and prunes old ones.
func (s *Store) makeBackup(data []byte, rel string) (string, error) {
	dir := filepath.Join(append([]string{s.BackupRoot}, strings.Split(rel, "/")...)...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	now := time.Now()
	stamp := fmt.Sprintf("%s-%03d", now.Format("20060102-150405"), now.Nanosecond()/1e6)
	file := filepath.Join(dir, stamp+diagramExt)
	for n := 2; ; n++ {
		if _, err := os.Stat(file); errors.Is(err, os.ErrNotExist) {
			break
		}
		file = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stamp, n, diagramExt))
	}
	if err := atomicWrite(file, data); err != nil {
		return "", err
	}

	des, _ := os.ReadDir(dir)
	var names []string
	for _, de := range des {
		if strings.HasSuffix(de.Name(), diagramExt) {
			names = append(names, de.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	if len(names) > s.MaxBackupsPerFile {
		for _, stale := range names[s.MaxBackupsPerFile:] {
			_ = os.Remove(filepath.Join(dir, stale))
		}
	}
	return file, nil
}

// naturalLess compares names case-insensitively with digit runs compared numerically,
// like Finder / Explorer ordering.
func naturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		if unicode.IsDigit(ra[i]) && unicode.IsDigit(rb[j]) {
			si := i
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			sj := j
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na := strings.TrimLeft(string(ra[si:i]), "0")
			nb := strings.TrimLeft(string(rb[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ra[i] != rb[j] {
			return ra[i] < rb[j]
		}
		i++
		j++
	}
	if len(ra)-i != len(rb)-j {
		return len(ra)-i < len(rb)-j
	}
	return a < b
}
