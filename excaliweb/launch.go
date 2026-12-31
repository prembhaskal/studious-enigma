package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// appBrowser returns the path of a Chromium-family browser that supports --app, or "".
func appBrowser() string {
	var fixed []string
	var names []string
	switch runtime.GOOS {
	case "darwin":
		fixed = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
	case "windows":
		for _, env := range []string{"ProgramFiles", "ProgramFiles(x86)", "LocalAppData"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			fixed = append(fixed,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
		}
	default:
		names = []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"}
	}
	for _, p := range fixed {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	for _, n := range names {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// openAppWindow opens url in a chromeless browser window (--app), like a native app.
// It uses its own browser profile so the browser starts a separate process that lives
// exactly as long as the window; the returned channel closes when that window is closed.
// Returns nil if no suitable browser is installed or it can't be started.
func openAppWindow(url, profileDir string) <-chan struct{} {
	browser := appBrowser()
	if browser == "" {
		return nil
	}
	cmd := exec.Command(browser,
		"--app="+url,
		"--user-data-dir="+filepath.Join(profileDir, "app-profile"),
		"--no-first-run", "--no-default-browser-check",
		"--window-size=1280,820")
	if err := cmd.Start(); err != nil {
		return nil
	}
	started := time.Now()
	done := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		// A browser that hands off to another instance and exits at once says nothing
		// about the window; only treat a long-lived process as "the window closed".
		if time.Since(started) < 5*time.Second {
			return
		}
		close(done)
	}()
	return done
}
