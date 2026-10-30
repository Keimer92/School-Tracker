//go:build !android

package platform

import (
	"log"
	"os"
	"path/filepath"
	"sync"
)

// Directory names. The spaced form matches the product name and the folder
// already used for Backups/Documents.
const (
	appDirName       = "School Tracker"
	legacyAppDirName = "SchoolTracker"
)

var (
	appDirOnce sync.Once
	appDirPath string
)

// AppDataDir is the application data directory (settings, database).
//
// Windows: %APPDATA%\School Tracker
// macOS:   ~/Library/Application Support/School Tracker
// Linux:   $XDG_CONFIG_HOME/School Tracker
//
// Installs that still have the legacy "SchoolTracker" directory are migrated
// once by renaming it. If the rename fails (locked file, permissions), the
// legacy directory keeps being used so the user's database never goes
// "missing" after an update.
func AppDataDir() string {
	appDirOnce.Do(func() { appDirPath = resolveAppDataDir() })
	return appDirPath
}

func resolveAppDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil {
		base, _ = os.UserHomeDir()
	}
	dir := filepath.Join(base, appDirName)
	legacy := filepath.Join(base, legacyAppDirName)

	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if info, err := os.Stat(legacy); err != nil || !info.IsDir() {
		return dir
	}
	if err := os.Rename(legacy, dir); err == nil {
		return dir
	}
	// A concurrent instance may have completed the migration while this one
	// was renaming.
	if _, err := os.Stat(legacy); os.IsNotExist(err) {
		if _, err := os.Stat(dir); err == nil {
			return dir
		}
	}
	log.Printf("[platform] could not move %q to %q; keeping the legacy directory", legacy, dir)
	return legacy
}

// DocumentsDir is the user's "Documents" folder.
func DocumentsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return AppDataDir()
	}
	return filepath.Join(home, "Documents")
}

// CacheDir is the application cache directory.
func CacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, appDirName)
}
