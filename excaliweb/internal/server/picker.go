package server

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// errNoPicker means this machine has no folder dialog we can drive; the UI falls back to a typed path.
var errNoPicker = errors.New("no folder picker available")

// pickFolder shows the OS's native folder dialog (the server runs on the user's own
// machine, so it can open one). It returns "" if the user cancelled.
func pickFolder(startDir string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	const prompt = "Choose the folder to browse (e.g. a folder inside Google Drive > My Drive)"

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		script := `POSIX path of (choose folder with prompt "` + prompt + `"`
		if startDir != "" {
			script += ` default location POSIX file "` + escapeAppleScript(startDir) + `"`
		}
		script += `)`
		cmd = exec.CommandContext(ctx, "osascript", "-e", script)
	case "windows":
		ps := `Add-Type -AssemblyName System.Windows.Forms; ` +
			`$d = New-Object System.Windows.Forms.FolderBrowserDialog; ` +
			`$d.Description = '` + prompt + `'; ` +
			`$d.SelectedPath = $env:EXCALIWEB_START; ` +
			`if ($d.ShowDialog() -eq 'OK') { [Console]::Out.Write($d.SelectedPath) }`
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-STA", "-Command", ps)
		cmd.Env = append(cmd.Environ(), "EXCALIWEB_START="+startDir) // keeps the path out of the script text
	default:
		switch {
		case hasCmd("zenity"):
			cmd = exec.CommandContext(ctx, "zenity", "--file-selection", "--directory", "--title="+prompt)
			if startDir != "" {
				cmd.Args = append(cmd.Args, "--filename="+strings.TrimRight(startDir, "/")+"/")
			}
		case hasCmd("kdialog"):
			start := startDir
			if start == "" {
				start = "."
			}
			cmd = exec.CommandContext(ctx, "kdialog", "--getexistingdirectory", start, "--title", prompt)
		default:
			return "", errNoPicker
		}
	}

	out, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) { // osascript, zenity and kdialog exit non-zero on cancel
			return "", nil
		}
		return "", errNoPicker // the tool couldn't even start
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), "/"), nil
}

func hasCmd(name string) bool { _, err := exec.LookPath(name); return err == nil }

func escapeAppleScript(s string) string {
	return strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s)
}
