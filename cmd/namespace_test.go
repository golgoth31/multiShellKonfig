package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
)

func TestNamespaceCompletionDoesNotExecuteExec(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "executed")
	filename := filepath.Join(t.TempDir(), "config")
	content := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: test
contexts:
- name: test
  context:
    cluster: cluster
    namespace: default
clusters:
- name: cluster
  cluster:
    server: https://127.0.0.1:1
users:
- name: user
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: /usr/bin/touch
      args: [%q]
`, marker)
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KUBECONFIG", filename)
	suggestions, directive := namespaceCmd.ValidArgsFunction(namespaceCmd, nil, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("unexpected completion directive %v", directive)
	}
	if len(suggestions) != 1 || suggestions[0] != "default" {
		t.Fatalf("unexpected suggestions %v", suggestions)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("completion executed exec plugin: %v", err)
	}
}
