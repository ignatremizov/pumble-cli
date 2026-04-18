package errors_test

import (
	"testing"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

func TestExitCodeMappingBuckets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want int
	}{
		{name: "config", err: coreerrors.New(coreerrors.CodeConfigInvalid, coreerrors.StageConfig, "bad config"), want: 2},
		{name: "auth", err: coreerrors.New(coreerrors.CodeCredentialMissing, coreerrors.StageAuth, "bad auth"), want: 3},
		{name: "resolution", err: coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "bad target"), want: 4},
		{name: "preview", err: coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StagePreview, "preview blocked"), want: 4},
		{name: "remote", err: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageRemote, "remote failed"), want: 5},
		{name: "download", err: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageDownload, "download failed"), want: 5},
		{name: "upload", err: coreerrors.New(coreerrors.CodeRemoteFailure, coreerrors.StageUpload, "upload failed"), want: 5},
		{name: "local fs", err: coreerrors.New(coreerrors.CodeCredentialStorage, coreerrors.StageLocalFS, "fs failed"), want: 6},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := coreerrors.ExitCode(testCase.err)
			if got != testCase.want {
				t.Fatalf("ExitCode() = %d, want %d", got, testCase.want)
			}
		})
	}
}
