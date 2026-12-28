package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestShellWrapperPreservesArgumentsAndStatus(t *testing.T) {
	for _, shellName := range []string{"bash", "zsh"} {
		t.Run(shellName, func(t *testing.T) {
			if _, err := exec.LookPath(shellName); err != nil {
				t.Skipf("%s is not installed", shellName)
			}
			script, err := shellWrapper(shellName)
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			wrapperPath := filepath.Join(dir, "wrapper.sh")
			if err := os.WriteFile(wrapperPath, []byte(script), 0600); err != nil {
				t.Fatal(err)
			}
			fakeBin := filepath.Join(dir, "bin")
			if err := os.Mkdir(fakeBin, 0700); err != nil {
				t.Fatal(err)
			}
			fakeScript := `#!/bin/sh
if [ "$1" = "genid" ]; then
  printf '%s\n' "$REQUEST_FILE"
  exit 0
fi
{
  printf '%s\n' "$#"
  for arg in "$@"; do
    printf '%s\n' "$arg"
  done
} > "$ARGS_FILE"
printf 'KUBECONFIGTOUSE:/tmp/new config' > "$REQUEST_FILE"
exit 42
`
			if err := os.WriteFile(filepath.Join(fakeBin, "msk-bin"), []byte(fakeScript), 0700); err != nil {
				t.Fatal(err)
			}
			requestDir, err := os.MkdirTemp("", "msk-test-")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(requestDir)
			requestFile := filepath.Join(requestDir, "result")
			if err := os.WriteFile(requestFile, nil, 0600); err != nil {
				t.Fatal(err)
			}
			argsFile := filepath.Join(dir, "args")
			statusFile := filepath.Join(dir, "status")
			kubeconfigFile := filepath.Join(dir, "kubeconfig")
			command := exec.Command(shellName, "-c", `source "$1"; msk "arg with spaces"; msk_status=$?; printf '%s\n' "$msk_status" > "$STATUS_FILE"; printf '%s' "$KUBECONFIG" > "$KUBE_OUT"; exit "$msk_status"`, "shell", wrapperPath)
			command.Env = append(os.Environ(),
				"PATH="+fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"),
				"REQUEST_FILE="+requestFile,
				"ARGS_FILE="+argsFile,
				"STATUS_FILE="+statusFile,
				"KUBE_OUT="+kubeconfigFile,
			)
			var output bytes.Buffer
			command.Stdout = &output
			command.Stderr = &output
			err = command.Run()
			exitError, ok := err.(*exec.ExitError)
			if !ok || exitError.ExitCode() != 42 {
				t.Fatalf("expected exit status 42, got %v; output: %s", err, output.String())
			}
			content, readErr := os.ReadFile(argsFile)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(content) != "1\narg with spaces\n" {
				t.Fatalf("arguments changed: %q", content)
			}
			status, readErr := os.ReadFile(statusFile)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(status) != "42\n" {
				t.Fatalf("unexpected wrapper status %q", status)
			}
			kubeconfig, readErr := os.ReadFile(kubeconfigFile)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(kubeconfig) != "/tmp/new config" {
				t.Fatalf("KUBECONFIG was not updated: %q", kubeconfig)
			}
		})
	}
}
