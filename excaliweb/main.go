// excaliweb: browse, open and save .excalidraw files in a local folder (e.g. Google Drive
// for desktop) from your browser. Works on macOS, Linux and Windows.
//
//	excaliweb                       configured ROOT, else last folder, else Google Drive's "My Drive"
//	excaliweb <folder>              browse that folder
//	excaliweb <file.excalidraw>     open a diagram (created empty if it doesn't exist yet)
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"excaliweb/internal/server"
	"excaliweb/internal/settings"
	"excaliweb/internal/webui"
)

const emptyScene = `{"type":"excalidraw","version":2,"source":"excaliweb","elements":[],"appState":{"viewBackgroundColor":"#ffffff"},"files":{}}` + "\n"

func main() {
	port := flag.Int("port", 0, "port to listen on (0 = pick a free one)")
	noOpen := flag.Bool("no-open", false, "don't open a window; just print the URL")
	noApp := flag.Bool("no-app", false, "use the default browser (a tab) instead of a Chrome/Edge app window")
	webDir := flag.String("web", "", "serve the UI from this directory instead of the embedded copy (development)")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: excaliweb [flags] [folder | file.excalidraw ...]")
		flag.PrintDefaults()
	}
	flag.Parse()

	if err := run(*port, *noOpen, *noApp, *webDir, flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, "excaliweb:", err)
		os.Exit(1)
	}
}

func run(port int, noOpen, noApp bool, webDir string, paths []string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	support, err := settings.SupportDir()
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := checkPath(p); err != nil {
			return err
		}
	}

	app := server.NewApp(settings.Load(support, home), home)
	app.Open(paths)

	ui := webui.FS()
	if webDir != "" {
		ui = os.DirFS(webDir)
	}
	srv := server.New(app, ui)

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	url := srv.LaunchURL(ln.Addr())
	httpSrv := &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	fmt.Println("Excaliweb is running. Press Ctrl+C to quit.")
	fmt.Println(url)
	var windowClosed <-chan struct{} // nil blocks forever: only Ctrl+C quits
	if !noOpen {
		if !noApp {
			windowClosed = openAppWindow(url, support)
			if windowClosed != nil {
				fmt.Println("(Opened in an app window; closing it quits Excaliweb. Use -no-app for a normal browser tab.)")
			}
		}
		if windowClosed == nil { // -no-app, or no Chromium-family browser found
			if err := openBrowser(url); err != nil {
				fmt.Fprintln(os.Stderr, "couldn't open a browser; open the URL above yourself:", err)
			}
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- httpSrv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		return stopServer(httpSrv)
	case <-windowClosed:
		return stopServer(httpSrv)
	}
}

func stopServer(httpSrv *http.Server) error {
	shutdown, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(shutdown); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// checkPath validates a command-line argument, creating an empty diagram if it names a
// .excalidraw file that doesn't exist yet.
func checkPath(arg string) error {
	info, err := os.Stat(arg)
	if err == nil {
		if info.IsDir() || strings.EqualFold(filepath.Ext(arg), ".excalidraw") {
			return nil
		}
		return fmt.Errorf("expected a folder or a .excalidraw file: %s", arg)
	}
	if !strings.EqualFold(filepath.Ext(arg), ".excalidraw") {
		return fmt.Errorf("expected a folder or a .excalidraw file: %s", arg)
	}
	if dir := filepath.Dir(arg); !isDir(dir) {
		return fmt.Errorf("no such folder: %s", dir)
	}
	if err := os.WriteFile(arg, []byte(emptyScene), 0o644); err != nil {
		return err
	}
	abs, _ := filepath.Abs(arg)
	fmt.Println("Created", abs)
	return nil
}

func isDir(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.IsDir()
}

func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
