package paths

import (
	"os"
	"path/filepath"
)

// LinuxSessionPaths contains Linux-first desktop and browser session-store candidates.
type LinuxSessionPaths struct {
	DesktopLevelDBDir                string
	DesktopCookieDB                  string
	ChromiumCookieDBCandidates       []string
	ChromiumProfileRootDirCandidates []string
	FirefoxProfilesRootDirCandidates []string
}

// DefaultLinuxSessionPaths returns the preferred Linux session-store locations for v1.
func DefaultLinuxSessionPaths() (LinuxSessionPaths, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return LinuxSessionPaths{}, err
	}

	return LinuxSessionPaths{
		DesktopLevelDBDir: filepath.Join(home, ".config", "pumble-desktop", "Local Storage", "leveldb"),
		DesktopCookieDB:   filepath.Join(home, ".config", "pumble-desktop", "Cookies"),
		ChromiumCookieDBCandidates: []string{
			filepath.Join(home, ".config", "google-chrome", "Default", "Cookies"),
			filepath.Join(home, ".config", "chromium", "Default", "Cookies"),
		},
		ChromiumProfileRootDirCandidates: []string{
			filepath.Join(home, ".config", "google-chrome"),
			filepath.Join(home, ".config", "chromium"),
		},
		FirefoxProfilesRootDirCandidates: []string{
			filepath.Join(home, ".mozilla", "firefox"),
			filepath.Join(home, "snap", "firefox", "common", ".mozilla", "firefox"),
		},
	}, nil
}
