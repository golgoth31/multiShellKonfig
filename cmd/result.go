package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	"github.com/rs/zerolog/log"
	"github.com/spf13/cobra"
)

const (
	// resultPrefix marks a kubeconfig path for the shell wrapper.
	resultPrefix      = "KUBECONFIGTOUSE:"
	requestDirPrefix  = "msk-"
	requestResultFile = "result"
)

// requestID returns the result file requested by the shell wrapper, or an empty
// string with --no-id.
func requestID() (string, error) {
	if noID {
		return "", nil
	}
	reqID := os.Getenv("MSK_REQID")
	if reqID == "" {
		return "", errNoReqID
	}
	return reqID, nil
}

// emitKubeconfig tells the shell wrapper which kubeconfig to use, through the
// result file or on stdout with --no-id.
func emitKubeconfig(cmd *cobra.Command, reqID, kubeconfigPath string) error {
	log.Debug().Msg(resultPrefix + kubeconfigPath)
	if !noID {
		return writeCommandResult(reqID, kubeconfigPath)
	}
	_, err := fmt.Fprintln(cmd.OutOrStdout(), resultPrefix+kubeconfigPath)
	return err
}

// newRequestFile creates an empty result file in a private directory.
func newRequestFile() (string, error) {
	dir, err := os.MkdirTemp("", requestDirPrefix)
	if err != nil {
		return "", err
	}
	filename := filepath.Join(dir, requestResultFile)
	if err := os.WriteFile(filename, nil, filePerm); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return filename, nil
}

func writeCommandResult(requestID, kubeconfigPath string) error {
	tempDir := filepath.Clean(os.TempDir())
	dir, file := filepath.Split(requestID)
	dir = filepath.Clean(dir)
	if filepath.Clean(requestID) != requestID || filepath.Dir(dir) != tempDir ||
		!strings.HasPrefix(filepath.Base(dir), requestDirPrefix) || file != requestResultFile {
		return errors.New("invalid request path")
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != dirPerm {
		return errors.New("unsafe request directory")
	}
	// Only answer a request made by genid: the file must already exist.
	if _, err := os.Lstat(requestID); err != nil {
		return err
	}
	name := filepath.Join(filepath.Base(dir), file)
	return securefs.WriteFileAtomic(tempDir, name, []byte(resultPrefix+kubeconfigPath), filePerm)
}
