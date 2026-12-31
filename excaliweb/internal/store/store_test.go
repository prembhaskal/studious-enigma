package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	t    *testing.T
	tmp  string
	root string
	s    *Store
}

func newFixture(t *testing.T) *fixture {
	tmp := t.TempDir()
	root := filepath.Join(tmp, "My Drive")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return &fixture{t, tmp, root, New(root, filepath.Join(tmp, "backups"))}
}

func rect(id string) map[string]any {
	return map[string]any{"id": id, "type": "rectangle", "isDeleted": false}
}
func deletedRect(id string) map[string]any {
	return map[string]any{"id": id, "type": "rectangle", "isDeleted": true}
}
func image(id, fileID string) map[string]any {
	return map[string]any{"id": id, "type": "image", "fileId": fileID, "isDeleted": false}
}

func scene(elements []map[string]any, files map[string]any) []byte {
	if elements == nil {
		elements = []map[string]any{}
	}
	if files == nil {
		files = map[string]any{}
	}
	b, err := json.Marshal(map[string]any{
		"type": "excalidraw", "version": 2, "source": "test",
		"elements": elements, "appState": map[string]any{}, "files": files,
	})
	if err != nil {
		panic(err)
	}
	return b
}

func els(e ...map[string]any) []map[string]any { return e }

func (f *fixture) disk(rel string) []byte {
	b, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (f *fixture) create(rel string, data []byte) string {
	r, err := f.s.Save(rel, data, SaveOptions{})
	if err != nil || r.Status != Saved {
		f.t.Fatalf("create %s: %v %+v", rel, err, r)
	}
	return r.Fingerprint
}

func eq(t *testing.T, got, want any) {
	t.Helper()
	if g, w := toJSON(got), toJSON(want); g != w {
		t.Fatalf("got %s, want %s", g, w)
	}
}

func toJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func TestResolveRejectsEscapes(t *testing.T) {
	f := newFixture(t)
	for _, bad := range []string{"../x.excalidraw", "a/../../x", "/etc/passwd", "a//b", "./a", "a/.", `a\b`, "C:/x"} {
		if _, err := f.s.Resolve(bad); err == nil {
			t.Errorf("Resolve(%q) should fail", bad)
		}
	}
	if p, _ := f.s.Resolve(""); p != f.s.Root {
		t.Errorf("empty = %q", p)
	}
	if p, _ := f.s.Resolve("a/b.excalidraw"); p != filepath.Join(f.s.Root, "a", "b.excalidraw") {
		t.Errorf("got %q", p)
	}
}

func TestRelativePath(t *testing.T) {
	f := newFixture(t)
	check := func(p, want string, ok bool) {
		t.Helper()
		got, gotOK := f.s.RelativePath(p)
		if got != want || gotOK != ok {
			t.Errorf("RelativePath(%q) = %q,%v want %q,%v", p, got, gotOK, want, ok)
		}
	}
	check(f.root, "", true)
	check(filepath.Join(f.root, "x", "y.excalidraw"), "x/y.excalidraw", true)
	check(filepath.Join(f.tmp, "elsewhere.excalidraw"), "", false)
	check(filepath.Join(f.tmp, "My Drive2", "x.excalidraw"), "", false)
}

func TestListShowsFoldersThenDiagramsOnly(t *testing.T) {
	f := newFixture(t)
	for _, d := range []string{"zeta", "Alpha", ".hidden"} {
		os.MkdirAll(filepath.Join(f.root, d), 0o755)
	}
	for _, n := range []string{"b.excalidraw", "A.excalidraw", "notes.txt", "b.png", ".x.excalidraw", "10.excalidraw", "9.excalidraw"} {
		os.WriteFile(filepath.Join(f.root, n), []byte("{}"), 0o644)
	}
	entries, err := f.s.List("")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	eq(t, names, []string{"Alpha", "zeta", "9.excalidraw", "10.excalidraw", "A.excalidraw", "b.excalidraw"})
	if !entries[0].IsDir || entries[0].Path != "Alpha" || entries[2].IsDir {
		t.Errorf("bad entries %+v", entries)
	}
	if sub, _ := f.s.List("Alpha"); len(sub) != 0 {
		t.Errorf("Alpha not empty: %+v", sub)
	}
}

func TestCreateThenRefuseToCreateOverExisting(t *testing.T) {
	f := newFixture(t)
	fp := f.create("d.excalidraw", scene(els(rect("r1")), nil))
	if fp != Fingerprint(scene(els(rect("r1")), nil)) {
		t.Fatal("fingerprint mismatch")
	}
	r, err := f.s.Save("d.excalidraw", scene(nil, nil), SaveOptions{})
	if err != nil || r.Status != Conflict || r.Fingerprint != fp {
		t.Fatalf("got %+v %v", r, err)
	}
	eq(t, string(f.disk("d.excalidraw")), string(scene(els(rect("r1")), nil)))
}

func TestSaveOverExpectedVersionKeepsBackup(t *testing.T) {
	f := newFixture(t)
	v1 := scene(els(rect("r1")), nil)
	v2 := scene(els(rect("r1"), rect("r2")), nil)
	fp1 := f.create("d.excalidraw", v1)
	r, err := f.s.Save("d.excalidraw", v2, SaveOptions{Expected: fp1})
	if err != nil || r.Status != Saved || r.Backup == "" {
		t.Fatalf("got %+v %v", r, err)
	}
	if r.Fingerprint != Fingerprint(v2) || string(f.disk("d.excalidraw")) != string(v2) {
		t.Fatal("new version not written")
	}
	if b, _ := os.ReadFile(r.Backup); string(b) != string(v1) {
		t.Fatal("backup is not the old version")
	}
	if strings.HasPrefix(r.Backup, f.root) {
		t.Fatal("backups must live outside the synced folder")
	}
}

func TestStaleVersionIsAConflictAndLeavesFileAlone(t *testing.T) {
	f := newFixture(t)
	fp1 := f.create("d.excalidraw", scene(els(rect("a")), nil))
	remote := scene(els(rect("remote")), nil)
	os.WriteFile(filepath.Join(f.root, "d.excalidraw"), remote, 0o644)

	mine := scene(els(rect("mine")), nil)
	r, _ := f.s.Save("d.excalidraw", mine, SaveOptions{Expected: fp1})
	if r.Status != Conflict || r.Fingerprint != Fingerprint(remote) {
		t.Fatalf("got %+v", r)
	}
	if string(f.disk("d.excalidraw")) != string(remote) {
		t.Fatal("file was touched")
	}
	r, _ = f.s.Save("d.excalidraw", mine, SaveOptions{Expected: fp1, Force: true})
	if r.Status != Saved || string(f.disk("d.excalidraw")) != string(mine) {
		t.Fatalf("force should overwrite: %+v", r)
	}
}

func TestDeletedFileIsAConflict(t *testing.T) {
	f := newFixture(t)
	fp := f.create("d.excalidraw", scene(els(rect("r1")), nil))
	os.Remove(filepath.Join(f.root, "d.excalidraw"))
	r, _ := f.s.Save("d.excalidraw", scene(els(rect("r1")), nil), SaveOptions{Expected: fp})
	if r.Status != Conflict || r.Fingerprint != "" {
		t.Fatalf("got %+v", r)
	}
	if ok, _ := f.s.Exists("d.excalidraw"); ok {
		t.Fatal("should not exist")
	}
	r, _ = f.s.Save("d.excalidraw", scene(els(rect("r1")), nil), SaveOptions{Expected: fp, Force: true})
	if r.Status != Saved {
		t.Fatalf("force should recreate: %+v", r)
	}
	if ok, _ := f.s.Exists("d.excalidraw"); !ok {
		t.Fatal("should exist")
	}
}

func TestRejectsNonScenesWithoutTouchingDisk(t *testing.T) {
	f := newFixture(t)
	good := scene(els(rect("r1")), nil)
	fp := f.create("d.excalidraw", good)
	for _, bad := range []string{"", "{", "[]", `{"type":"excalidrawlib","elements":[]}`, `{"type":"excalidraw"}`} {
		_, err := f.s.Save("d.excalidraw", []byte(bad), SaveOptions{Expected: fp, Force: true})
		if !errors.Is(err, ErrNotAScene) {
			t.Errorf("%q: got %v", bad, err)
		}
	}
	if string(f.disk("d.excalidraw")) != string(good) {
		t.Fatal("file was touched")
	}
	if _, err := f.s.Save("d.json", good, SaveOptions{}); err == nil {
		t.Error("non-.excalidraw name should fail")
	}
	_, err := f.s.Save("missing/d.excalidraw", good, SaveOptions{})
	var mf MissingFolderError
	if !errors.As(err, &mf) || mf.Folder != "missing" {
		t.Errorf("got %v", err)
	}
}

func TestEmptyingADiagramNeedsConfirmation(t *testing.T) {
	f := newFixture(t)
	fp := f.create("d.excalidraw", scene(els(rect("a"), rect("b")), nil))
	empty := scene(els(deletedRect("a")), nil)
	r, _ := f.s.Save("d.excalidraw", empty, SaveOptions{Expected: fp})
	if r.Status != NeedsConfirmation || len(r.Problems) != 1 || !strings.Contains(r.Problems[0], "emptied") {
		t.Fatalf("got %+v", r)
	}
	r, _ = f.s.Save("d.excalidraw", empty, SaveOptions{Expected: fp, AllowDataLoss: true})
	if r.Status != Saved {
		t.Fatalf("allowDataLoss should save: %+v", r)
	}
	f.create("new.excalidraw", scene(nil, nil)) // a brand-new empty diagram is fine
}

func TestDroppingImageDataNeedsConfirmation(t *testing.T) {
	f := newFixture(t)
	file := map[string]any{"id": "f1", "mimeType": "image/png", "dataURL": "data:image/png;base64,AAAA"}
	fp := f.create("d.excalidraw", scene(els(image("i1", "f1")), map[string]any{"f1": file}))

	r, _ := f.s.Save("d.excalidraw", scene(els(image("i1", "f1")), nil), SaveOptions{Expected: fp})
	if r.Status != NeedsConfirmation || !strings.Contains(r.Problems[0], "image") {
		t.Fatalf("got %+v", r)
	}
	r, _ = f.s.Save("d.excalidraw", scene(els(rect("r")), nil), SaveOptions{Expected: fp})
	if r.Status != Saved {
		t.Fatalf("removing an image is allowed: %+v", r)
	}
}

func TestIdenticalSaveIsANoOp(t *testing.T) {
	f := newFixture(t)
	data := scene(els(rect("r1")), nil)
	fp := f.create("d.excalidraw", data)
	r, _ := f.s.Save("d.excalidraw", data, SaveOptions{Expected: fp})
	if r.Status != Saved || r.Fingerprint != fp || r.Backup != "" {
		t.Fatalf("got %+v", r)
	}
}

func TestBackupsArePruned(t *testing.T) {
	f := newFixture(t)
	f.s.MaxBackupsPerFile = 3
	fp := f.create("d.excalidraw", scene(nil, nil))
	for i := 0; i < 6; i++ {
		r, err := f.s.Save("d.excalidraw", scene(els(rect(string(rune('a'+i)))), nil),
			SaveOptions{Expected: fp, AllowDataLoss: true})
		if err != nil || r.Status != Saved {
			t.Fatalf("save %d: %+v %v", i, r, err)
		}
		fp = r.Fingerprint
	}
	des, _ := os.ReadDir(filepath.Join(f.tmp, "backups", "d.excalidraw"))
	if len(des) != 3 {
		t.Fatalf("got %d backups", len(des))
	}
}

func TestSavesIntoSubfoldersAndBacksUpPerPath(t *testing.T) {
	f := newFixture(t)
	os.MkdirAll(filepath.Join(f.root, "team", "arch"), 0o755)
	fp := f.create("team/arch/flow.excalidraw", scene(els(rect("a")), nil))
	b := scene(els(rect("b")), nil)
	r, err := f.s.Save("team/arch/flow.excalidraw", b, SaveOptions{Expected: fp})
	if err != nil || r.Backup == "" {
		t.Fatalf("got %+v %v", r, err)
	}
	if !strings.Contains(filepath.ToSlash(r.Backup), "backups/team/arch/flow.excalidraw/") {
		t.Errorf("backup path %q", r.Backup)
	}
	data, _, _ := f.s.Read("team/arch/flow.excalidraw")
	if string(data) != string(b) {
		t.Error("read mismatch")
	}
	if got, _ := f.s.Fingerprint("team/arch/flow.excalidraw"); got != Fingerprint(b) {
		t.Error("fingerprint mismatch")
	}
	if got, _ := f.s.Fingerprint("team/arch/nope.excalidraw"); got != "" {
		t.Error("missing file should have empty fingerprint")
	}
}

func TestNoTempFilesLeftBehind(t *testing.T) {
	f := newFixture(t)
	fp := f.create("d.excalidraw", scene(nil, nil))
	f.s.Save("d.excalidraw", scene(els(rect("r1")), nil), SaveOptions{Expected: fp})
	des, _ := os.ReadDir(f.root)
	if len(des) != 1 || des[0].Name() != "d.excalidraw" {
		t.Fatalf("got %v", des)
	}
}

func TestWritePNGBesideDiagram(t *testing.T) {
	f := newFixture(t)
	png := append(append([]byte{}, pngMagic...), 1, 2, 3)
	if rel, err := f.s.WritePNG("d.excalidraw", png); err != nil || rel != "d.png" {
		t.Fatalf("got %q %v", rel, err)
	}
	if string(f.disk("d.png")) != string(png) {
		t.Fatal("png mismatch")
	}
	png2 := append(append([]byte{}, png...), 4)
	if _, err := f.s.WritePNG("d.excalidraw", png2); err != nil || string(f.disk("d.png")) != string(png2) {
		t.Fatal("overwrite failed")
	}
	if _, err := f.s.WritePNG("d.excalidraw", []byte("nope")); err == nil {
		t.Error("non-PNG should fail")
	}
	if _, err := f.s.WritePNG("d.txt", png); err == nil {
		t.Error("non-diagram should fail")
	}
}

func TestDriveLocatorPrefersPlainAccountFolder(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	cloud := filepath.Join(home, "Library", "CloudStorage")
	for _, name := range []string{"GoogleDrive-me@x.com (16-08-24 10:09 AM)", "GoogleDrive-me@x.com", "iCloudDrive-iCloudDrive"} {
		os.MkdirAll(filepath.Join(cloud, name, "My Drive"), 0o755)
	}
	if got, want := DefaultDriveRoot(home), filepath.Join(cloud, "GoogleDrive-me@x.com", "My Drive"); got != want {
		t.Errorf("got %q want %q", got, want)
	}
	if got := DefaultDriveRoot(filepath.Join(tmp, "nobody")); got != "" {
		t.Errorf("got %q", got)
	}
}
