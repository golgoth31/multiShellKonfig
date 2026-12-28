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
			requireShell(t, shellName)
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
			command := exec.Command(shellName, "-c", `source "$1"; msk "arg with spaces" "" "a*"; msk_status=$?; printf '%s\n' "$msk_status" > "$STATUS_FILE"; printf '%s' "$KUBECONFIG" > "$KUBE_OUT"; exit "$msk_status"`, "shell", wrapperPath)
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
			if string(content) != "3\narg with spaces\n\na*\n" {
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

// requireShell skips the test if the shell is missing, except in CI, where a
// skip would hide the loss of coverage.
func requireShell(t *testing.T, shellName string) {
	t.Helper()
	if _, err := exec.LookPath(shellName); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is not installed", shellName)
		}
		t.Skipf("%s is not installed", shellName)
	}
}

func TestShellWrapperOutcomes(t *testing.T) {
	const fakeBin = `#!/bin/sh
if [ "$1" = "genid" ]; then
  [ -n "$GENID_FAILS" ] && exit 1
  mkdir "$REQUEST_DIR" && : > "$REQUEST_DIR/result" && echo "$REQUEST_DIR/result"
  exit
fi
: > "$CALLED_FILE"
case "$1" in
  select) printf 'KUBECONFIGTOUSE:/new' > "$MSK_REQID" ;;
  stdout) echo 'KUBECONFIGTOUSE:/new' ;;
  help) echo 'some help' ;;
  fail) exit 3 ;;
esac
`
	tests := []struct {
		arg, genidFails, want string
		called                bool
	}{
		{arg: "select", want: "status=0 kubeconfig=/new reqid=unset\n", called: true},
		{arg: "stdout", want: "status=0 kubeconfig=/new reqid=unset\n", called: true},
		{arg: "help", want: "some help\nstatus=0 kubeconfig=/old reqid=unset\n", called: true},
		{arg: "fail", want: "status=3 kubeconfig=/old reqid=unset\n", called: true},
		{arg: "select", genidFails: "1", want: "status=1 kubeconfig=/old reqid=unset\n"},
	}
	for _, shellName := range []string{"bash", "zsh"} {
		for _, tt := range tests {
			t.Run(shellName+"/"+tt.arg+tt.genidFails, func(t *testing.T) {
				requireShell(t, shellName)
				wrapper, err := shellWrapper(shellName)
				if err != nil {
					t.Fatal(err)
				}
				dir := t.TempDir()
				if err := os.WriteFile(filepath.Join(dir, "msk-bin"), []byte(fakeBin), 0700); err != nil {
					t.Fatal(err)
				}
				requestDir := filepath.Join(dir, "request")
				calledFile := filepath.Join(dir, "called")
				script := wrapper + `
msk "$1"
echo "status=$? kubeconfig=$KUBECONFIG reqid=${MSK_REQID-unset}"`
				command := exec.Command(shellName, "-c", script, "shell", tt.arg)
				command.Env = append(os.Environ(),
					"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"KUBECONFIG=/old",
					"REQUEST_DIR="+requestDir,
					"CALLED_FILE="+calledFile,
					"GENID_FAILS="+tt.genidFails,
				)
				output, err := command.CombinedOutput()
				if err != nil {
					t.Fatalf("%v: %s", err, output)
				}
				if string(output) != tt.want {
					t.Fatalf("expected %q, got %q", tt.want, output)
				}
				if _, err := os.Stat(requestDir); !os.IsNotExist(err) {
					t.Fatalf("request directory was not removed: %v", err)
				}
				if _, err := os.Stat(calledFile); (err == nil) != tt.called {
					t.Fatalf("command called: %v, expected %v", err == nil, tt.called)
				}
			})
		}
	}
}
