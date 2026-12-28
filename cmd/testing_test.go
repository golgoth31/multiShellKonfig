package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/golgoth31/multiShellKonfig/internal/config"
	"github.com/spf13/cobra"
)

const execUser = `
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: /usr/bin/false`

// newKubeconfig returns a kubeconfig whose current context uses user, next to
// an unrelated user that needs an exec plugin.
func newKubeconfig(user string) string {
	return `apiVersion: v1
kind: Config
current-context: test
contexts:
- name: test
  context:
    cluster: cluster
    user: user
clusters:
- name: cluster
  cluster:
    server: https://127.0.0.1:1
users:
- name: other
  user:` + execUser + `
- name: user
  user:` + user + "\n"
}

// setupHome isolates the package globals and returns the path of a kubeconfig
// registered in the msk configuration.
func setupHome(t *testing.T, content string) string {
	t.Helper()
	oldData, oldHome, oldFile, oldContexts, oldNoID := cfgData, homedir, cfgFile, cfgContextsPath, noID
	t.Cleanup(func() {
		cfgData, homedir, cfgFile, cfgContextsPath, noID = oldData, oldHome, oldFile, oldContexts, oldNoID
	})
	homedir = t.TempDir()
	t.Setenv("HOME", homedir)
	cfgFile = filepath.Join(homedir, "msk", "config.yaml")
	cfgContextsPath = filepath.Join(homedir, "msk", "contexts")
	if err := os.MkdirAll(cfgContextsPath, 0700); err != nil {
		t.Fatal(err)
	}
	noID = true
	dir := filepath.Join(homedir, "project")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(dir, "config")
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", filename)
	cfgData = config.Konfigs{Konfigs: []config.Konfig{{Path: filename, ID: "id"}}}
	return filename
}

// runCommand calls RunE with flags set to true, and returns stdout.
func runCommand(t *testing.T, command *cobra.Command, args []string, flags ...string) (string, error) {
	t.Helper()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetContext(t.Context())
	defer command.SetOut(nil)
	for _, flag := range flags {
		if err := command.Flags().Set(flag, "true"); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = command.Flags().Set(flag, "false") }()
	}
	err := command.RunE(command, args)
	return output.String(), err
}
