package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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
printf '<%s>' "$@" > "$ARGS_FILE"
case "$1" in
  select) printf 'KUBECONFIGTOUSE:/new' > "$MSK_REQID" ;;
  stdout) echo 'KUBECONFIGTOUSE:/new' ;;
  help) echo 'some help' ;;
  select-fail) printf 'KUBECONFIGTOUSE:/new config' > "$MSK_REQID"; exit 42 ;;
  fail) exit 3 ;;
esac
`
	// Unusual arguments must reach the binary unchanged.
	const extraArgs = "<arg with spaces><><a*>"
	tests := []struct {
		arg, genidFails, want string
	}{
		{arg: "select", want: "status=0 kubeconfig=/new reqid=unset\n"},
		{arg: "stdout", want: "status=0 kubeconfig=/new reqid=unset\n"},
		{arg: "help", want: "some help\nstatus=0 kubeconfig=/old reqid=unset\n"},
		{arg: "select-fail", want: "status=42 kubeconfig=/new config reqid=unset\n"},
		{arg: "fail", want: "status=3 kubeconfig=/old reqid=unset\n"},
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
				argsFile := filepath.Join(dir, "args")
				script := wrapper + `
msk "$1" "arg with spaces" "" "a*"
echo "status=$? kubeconfig=$KUBECONFIG reqid=${MSK_REQID-unset}"`
				command := exec.Command(shellName, "-c", script, "shell", tt.arg)
				command.Env = append(os.Environ(),
					"PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"),
					"KUBECONFIG=/old",
					"REQUEST_DIR="+requestDir,
					"ARGS_FILE="+argsFile,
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
				if tt.genidFails != "" {
					if _, err := os.Stat(argsFile); !os.IsNotExist(err) {
						t.Fatalf("command ran without a request file: %v", err)
					}
					return
				}
				if got, want := string(mustReadFile(t, argsFile)), "<"+tt.arg+">"+extraArgs; got != want {
					t.Fatalf("arguments changed: expected %s, got %s", want, got)
				}
			})
		}
	}
}
