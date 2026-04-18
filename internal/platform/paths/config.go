package paths

import (
	"os"
	"path/filepath"
)

const appDirName = "pumble-cli"

// ConfigDir returns the effective CLI config directory, preferring an explicit override.
func ConfigDir(override string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}

	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, appDirName), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".config", appDirName), nil
}
