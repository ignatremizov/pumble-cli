package paths

import (
	"os"
	"path/filepath"
	"testing"
)

func TestConfigDirUsesAbsoluteXDGConfigHome(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "/tmp/pumble-config")
	got, err := ConfigDir("")
	if err != nil {
		t.Fatalf("ConfigDir() error = %v", err)
	}
	want := filepath.Join("/tmp/pumble-config", "pumble-cli")
	if got != want {
		t.Fatalf("ConfigDir() = %q, want %q", got, want)
	}
}

func TestConfigDirRejectsRelativeXDGConfigHomeByFallingBack(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", "relative-config")

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir() error = %v", err)
	}

	got, err := ConfigDir("")
	if err != nil {
		t.Fatalf("ConfigDir() error = %v", err)
	}
	want := filepath.Join(home, ".config", "pumble-cli")
	if got != want {
		t.Fatalf("ConfigDir() = %q, want fallback %q", got, want)
	}
}

func TestConfigDirNormalizesRelativeOverrideToAbsolutePath(t *testing.T) {
	override := "./tmp-config"

	got, err := ConfigDir(override)
	if err != nil {
		t.Fatalf("ConfigDir() error = %v", err)
	}
	if !filepath.IsAbs(got) {
		t.Fatalf("ConfigDir() = %q, want absolute path", got)
	}

	want, err := filepath.Abs(override)
	if err != nil {
		t.Fatalf("filepath.Abs() error = %v", err)
	}
	if got != want {
		t.Fatalf("ConfigDir() = %q, want %q", got, want)
	}
}
