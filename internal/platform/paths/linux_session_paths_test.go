package paths

import (
	"path/filepath"
	"testing"
)

func TestDefaultLinuxSessionPathsIncludesCommonBrowserFallbackCandidates(t *testing.T) {
	t.Parallel()

	got, err := DefaultLinuxSessionPaths()
	if err != nil {
		t.Fatalf("DefaultLinuxSessionPaths() error = %v", err)
	}
	if len(got.ChromiumCookieDBCandidates) < 2 {
		t.Fatalf("ChromiumCookieDBCandidates = %v, want at least chrome and chromium", got.ChromiumCookieDBCandidates)
	}
	if len(got.ChromiumProfileRootDirCandidates) < 2 {
		t.Fatalf("ChromiumProfileRootDirCandidates = %v, want at least chrome and chromium profile roots", got.ChromiumProfileRootDirCandidates)
	}
	if len(got.FirefoxProfilesRootDirCandidates) < 2 {
		t.Fatalf("FirefoxProfilesRootDirCandidates = %v, want distro and snap paths", got.FirefoxProfilesRootDirCandidates)
	}
	if filepath.Base(got.ChromiumCookieDBCandidates[0]) != "Cookies" {
		t.Fatalf("first chromium cookie candidate = %q, want Cookies DB path", got.ChromiumCookieDBCandidates[0])
	}
}
