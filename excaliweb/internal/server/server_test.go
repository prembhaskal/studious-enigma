package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"excaliweb/internal/settings"
)

const sceneJSON = `{"type":"excalidraw","version":2,"elements":[{"id":"a","type":"rectangle"}],"files":{}}`

type env struct {
	t      *testing.T
	root   string
	srv    *Server
	ts     *httptest.Server
	client *http.Client
}

func newEnv(t *testing.T) *env {
	root := t.TempDir()
	t.Setenv("EXCALIWEB_ROOT", root)
	t.Setenv("HOME", t.TempDir())
	set := settings.Load(t.TempDir(), t.TempDir())
	app := NewApp(set, t.TempDir())
	srv := New(app, fstest.MapFS{"index.html": {Data: []byte("<html>ui</html>")}})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	jar := &cookieJar{}
	return &env{t, root, srv, ts, &http.Client{Jar: jar}}
}

type cookieJar struct{ cookies []*http.Cookie }

func (j *cookieJar) SetCookies(_ *url.URL, c []*http.Cookie) { j.cookies = append(j.cookies, c...) }
func (j *cookieJar) Cookies(*url.URL) []*http.Cookie         { return j.cookies }

func (e *env) login() {
	res, err := e.client.Get(e.ts.URL + "/?t=" + e.srv.token)
	if err != nil {
		e.t.Fatal(err)
	}
	res.Body.Close()
}

func (e *env) call(args map[string]any) map[string]any {
	e.t.Helper()
	b, _ := json.Marshal(args)
	res, err := e.client.Post(e.ts.URL+"/api/call", "application/json", bytes.NewReader(b))
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		e.t.Fatalf("status %d", res.StatusCode)
	}
	var out map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	return out
}

func TestAPIRequiresSessionCookie(t *testing.T) {
	e := newEnv(t)
	post := func(client *http.Client, host, ctype string) int {
		req, _ := http.NewRequest("POST", e.ts.URL+"/api/call", bytes.NewReader([]byte(`{"cmd":"state"}`)))
		req.Header.Set("Content-Type", ctype)
		if host != "" {
			req.Host = host
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if got := post(&http.Client{}, "", "application/json"); got != 403 {
		t.Errorf("no cookie: got %d", got)
	}
	e.login()
	if got := post(e.client, "", "application/json"); got != 200 {
		t.Errorf("with cookie: got %d", got)
	}
	if got := post(e.client, "evil.example.com", "application/json"); got != 403 {
		t.Errorf("foreign host: got %d", got)
	}
	if got := post(e.client, "", "text/plain"); got != 415 {
		t.Errorf("non-JSON: got %d", got)
	}
	res, _ := http.Get(e.ts.URL + "/?t=wrong")
	if res.StatusCode != 403 {
		t.Errorf("bad token: got %d", res.StatusCode)
	}
}

func TestSaveRoundTripAndConflict(t *testing.T) {
	e := newEnv(t)
	e.login()

	st := e.call(map[string]any{"cmd": "state"})["result"].(map[string]any)
	if resolved, _ := filepath.EvalSymlinks(e.root); st["root"] != e.root && st["root"] != resolved {
		t.Fatalf("root = %v", st["root"])
	}

	r := e.call(map[string]any{"cmd": "save", "path": "d.excalidraw", "content": sceneJSON})["result"].(map[string]any)
	if r["status"] != "saved" {
		t.Fatalf("create: %v", r)
	}
	fp := r["fingerprint"].(string)

	// Someone else changes the file; our next save must be refused.
	os.WriteFile(filepath.Join(e.root, "d.excalidraw"), []byte(`{"type":"excalidraw","elements":[]}`), 0o644)
	r = e.call(map[string]any{"cmd": "save", "path": "d.excalidraw", "content": sceneJSON, "fingerprint": fp})["result"].(map[string]any)
	if r["status"] != "conflict" {
		t.Fatalf("expected conflict: %v", r)
	}

	l := e.call(map[string]any{"cmd": "list", "dir": ""})["result"].(map[string]any)
	if entries := l["entries"].([]any); len(entries) != 1 || entries[0].(map[string]any)["kind"] != "file" {
		t.Fatalf("list: %v", l)
	}

	if msg := e.call(map[string]any{"cmd": "read", "path": "../x.excalidraw"})["error"]; msg == nil {
		t.Fatal("path escape must be an error")
	}
}

func TestChooseRootWithTypedPath(t *testing.T) {
	e := newEnv(t)
	e.login()
	dir := t.TempDir()
	r := e.call(map[string]any{"cmd": "chooseRoot", "path": dir})["result"].(map[string]any)
	if r["root"] == nil {
		t.Fatalf("got %v", r)
	}
	if msg := e.call(map[string]any{"cmd": "chooseRoot", "path": filepath.Join(dir, "nope")})["error"]; msg == nil {
		t.Fatal("missing folder must be an error")
	}
}
