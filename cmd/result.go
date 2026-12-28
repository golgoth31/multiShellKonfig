package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
)

func newRequestFile() (string, error) {
	dir, err := os.MkdirTemp("", "msk-")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, dirPerm); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	filename := filepath.Join(dir, "result")
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, filePerm)
	if err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return filename, nil
}

func writeCommandResult(requestID, kubeconfigPath string) error {
	clean := filepath.Clean(requestID)
	if !filepath.IsAbs(clean) || clean != requestID ||
		filepath.Dir(filepath.Dir(clean)) != filepath.Clean(os.TempDir()) ||
		filepath.Base(clean) != "result" {
		return errors.New("invalid request path")
	}
	if !strings.HasPrefix(filepath.Base(filepath.Dir(clean)), "msk-") {
		return errors.New("invalid request directory")
	}
	info, err := os.Lstat(filepath.Dir(clean))
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Mode().Perm() != dirPerm {
		return errors.New("unsafe request directory")
	}
	fileInfo, err := os.Lstat(clean)
	if err != nil {
		return err
	}
	if !fileInfo.Mode().IsRegular() || fileInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("unsafe request file: %s", clean)
	}
	return securefs.WriteFileAtomic(filepath.Dir(clean), filepath.Base(clean), []byte("KUBECONFIGTOUSE:"+kubeconfigPath), filePerm)
}
