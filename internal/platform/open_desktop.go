//go:build !android

package platform

import (
	"os/exec"
	"runtime"
)

// OpenPath reveals `path` in the system's default handler: a folder opens in the
// file manager, a file opens with its associated application.
//
// We deliberately do NOT go through `rundll32 url.dll,FileProtocolHandler` (the
// mechanism used by Wails' Browser.OpenURL on Windows): that path expects a URL
// and chokes on spaces/%20, so folders like "School Tracker/Instrumentos/..."
// silently failed to open. Calling the native opener directly is reliable.
func OpenPath(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	return cmd.Start()
}
