package files

import (
	"mime"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
)

// LocalInput is one validated local file selected for upload.
type LocalInput struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
	MIMEType  string `json:"mimeType"`
	Device    uint64 `json:"-"`
	Inode     uint64 `json:"-"`
}

// ValidateLocalInput validates one readable regular file for upload.
func ValidateLocalInput(path string) (LocalInput, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return LocalInput{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "upload file path is required")
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		return LocalInput{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to normalize upload file path", err)
	}
	linkInfo, err := os.Lstat(absPath)
	if err != nil {
		return LocalInput{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to stat upload file", err)
	}
	if linkInfo.Mode()&os.ModeSymlink != 0 {
		return LocalInput{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "upload path must not be a symlink")
	}
	info, err := os.Stat(absPath)
	if err != nil {
		return LocalInput{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to stat upload file", err)
	}
	if !info.Mode().IsRegular() {
		return LocalInput{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "upload path must point to one regular file")
	}
	if info.Size() <= 0 {
		return LocalInput{}, coreerrors.New(coreerrors.CodeCLIInvalid, coreerrors.StageLocalFS, "upload file must not be empty")
	}
	file, err := os.Open(absPath)
	if err != nil {
		return LocalInput{}, coreerrors.Wrap(coreerrors.CodeConfigInvalid, coreerrors.StageLocalFS, "failed to open upload file", err)
	}
	_ = file.Close()

	name := filepath.Base(absPath)
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if strings.TrimSpace(mimeType) == "" {
		mimeType = "application/octet-stream"
	}
	device, inode := fileIdentity(info)

	return LocalInput{
		Path:      absPath,
		Name:      name,
		SizeBytes: info.Size(),
		MIMEType:  mimeType,
		Device:    device,
		Inode:     inode,
	}, nil
}

func fileIdentity(info os.FileInfo) (uint64, uint64) {
	if info == nil {
		return 0, 0
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat == nil {
		return 0, 0
	}
	return stat.Dev, stat.Ino
}
