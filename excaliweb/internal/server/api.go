package server

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode/utf8"

	"excaliweb/internal/store"
)

// call mirrors the JS bridge of the macOS app: one command name plus JSON arguments,
// answered with a JSON result or an error message.
type call map[string]any

func (c call) str(key string) string { s, _ := c[key].(string); return s }
func (c call) boolean(key string) bool {
	b, _ := c[key].(bool)
	return b
}
func (c call) require(key string) (string, error) {
	s, ok := c[key].(string)
	if !ok {
		return "", fmt.Errorf("Missing argument: %s", key)
	}
	return s, nil
}

// io serialises file work so two saves can never interleave.
var io sync.Mutex

func (a *App) dispatch(cmd string, args call) (any, error) {
	switch cmd {
	case "state":
		return a.State(), nil
	case "chooseRoot":
		// With a path: use it (typed fallback). Without: show the OS folder dialog.
		p := args.str("path")
		if strings.TrimSpace(p) == "" {
			start := ""
			if st := a.Store(); st != nil {
				start = st.Root
			}
			picked, err := pickFolder(start)
			if errors.Is(err, errNoPicker) {
				return map[string]any{"root": nil, "unsupported": true}, nil
			}
			if err != nil || picked == "" {
				return map[string]any{"root": nil}, err
			}
			p = picked
		}
		root, err := a.SetRoot(p)
		if err != nil {
			return nil, err
		}
		return map[string]any{"root": root}, nil
	case "setPref":
		if args.str("key") == "pngOnSave" {
			a.Settings.SetPNGOnSave(args.boolean("value"))
		}
		return nil, nil
	case "reveal":
		if st := a.Store(); st != nil {
			if p, err := st.Resolve(args.str("path")); err == nil {
				reveal(p)
			}
		}
		return nil, nil
	case "log":
		fmt.Fprintf(os.Stderr, "[web] %s\n", args.str("message"))
		return nil, nil
	case "openExternal": // handled in the browser; kept so old UI builds don't break
		return nil, nil
	}

	io.Lock()
	defer io.Unlock()

	switch cmd {
	case "loadLibrary":
		b, err := os.ReadFile(a.Settings.LibraryFile())
		if err != nil {
			return map[string]any{"content": nil}, nil
		}
		return map[string]any{"content": string(b)}, nil
	case "saveLibrary":
		content, err := args.require("content")
		if err != nil {
			return nil, err
		}
		return nil, os.WriteFile(a.Settings.LibraryFile(), []byte(content), 0o644)
	}

	st := a.Store()
	if st == nil {
		return nil, errors.New("No folder selected")
	}
	switch cmd {
	case "list":
		dir := args.str("dir")
		entries, err := st.List(dir)
		if err != nil {
			return nil, err
		}
		out := make([]map[string]any, 0, len(entries))
		for _, e := range entries {
			kind := "file"
			if e.IsDir {
				kind = "dir"
			}
			out = append(out, map[string]any{
				"name": e.Name, "path": e.Path, "kind": kind,
				"mtime": float64(e.Modified.UnixNano()) / 1e9,
			})
		}
		return map[string]any{"dir": dir, "entries": out}, nil

	case "read":
		path, err := args.require("path")
		if err != nil {
			return nil, err
		}
		data, fp, err := st.Read(path)
		if err != nil {
			return nil, err
		}
		if !utf8Valid(data) {
			return nil, errors.New("File is not UTF-8 text")
		}
		if abs, err := st.Resolve(path); err == nil {
			a.Settings.NoteRecent(abs)
		}
		return map[string]any{"path": path, "content": string(data), "fingerprint": fp}, nil

	case "fingerprint":
		path, err := args.require("path")
		if err != nil {
			return nil, err
		}
		fp, err := st.Fingerprint(path)
		if err != nil {
			return nil, err
		}
		return map[string]any{"fingerprint": nullable(fp)}, nil

	case "exists":
		path, err := args.require("path")
		if err != nil {
			return nil, err
		}
		ok, err := st.Exists(path)
		return map[string]any{"exists": ok}, err

	case "save":
		path, err := args.require("path")
		if err != nil {
			return nil, err
		}
		content, err := args.require("content")
		if err != nil {
			return nil, err
		}
		res, err := st.Save(path, []byte(content), store.SaveOptions{
			Expected: args.str("fingerprint"), Force: args.boolean("force"), AllowDataLoss: args.boolean("allowDataLoss"),
		})
		if err != nil {
			return nil, err
		}
		switch res.Status {
		case store.Conflict:
			return map[string]any{"status": "conflict", "fingerprint": nullable(res.Fingerprint)}, nil
		case store.NeedsConfirmation:
			return map[string]any{"status": "needsConfirmation", "problems": res.Problems}, nil
		}
		if abs, err := st.Resolve(path); err == nil {
			a.Settings.NoteRecent(abs)
		}
		// The diagram is safely saved at this point; a PNG failure is reported, not returned as an error.
		var png, pngErr any
		if b64 := args.str("pngBase64"); b64 != "" {
			if data, err := base64.StdEncoding.DecodeString(b64); err != nil {
				pngErr = "Bad PNG data"
			} else if rel, err := st.WritePNG(path, data); err != nil {
				pngErr = err.Error()
			} else {
				png = rel
			}
		}
		return map[string]any{
			"status": "saved", "fingerprint": res.Fingerprint, "backup": nullable(res.Backup),
			"png": png, "pngError": pngErr,
		}, nil

	case "exportPng":
		b64, err := args.require("base64")
		if err != nil {
			return nil, err
		}
		path, err := args.require("path")
		if err != nil {
			return nil, err
		}
		data, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return nil, errors.New("Bad PNG data")
		}
		rel, err := st.WritePNG(path, data)
		if err != nil {
			return nil, err
		}
		return map[string]any{"png": rel}, nil
	}
	return nil, fmt.Errorf("Unknown command: %s", cmd)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func utf8Valid(b []byte) bool { return utf8.Valid(b) }

// reveal shows a file in the OS file manager (best effort).
func reveal(p string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "-R", p)
	case "windows":
		cmd = exec.Command("explorer", "/select,"+filepath.Clean(p))
	default:
		dir := p
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			dir = filepath.Dir(p)
		}
		cmd = exec.Command("xdg-open", dir)
	}
	_ = cmd.Start()
	if cmd.Process != nil {
		go cmd.Wait()
	}
}
