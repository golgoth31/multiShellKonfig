package cmd

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/spf13/cobra"
)

func TestNamespaceCompletionDoesNotExecuteExec(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	marker := filepath.Join(t.TempDir(), "executed")
	filename := filepath.Join(t.TempDir(), "config")
	content := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: test
contexts:
- name: test
  context:
    cluster: cluster
    user: user
    namespace: default
clusters:
- name: cluster
  cluster:
    server: %s
    insecure-skip-tls-verify: true
users:
- name: user
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: /usr/bin/touch
      args: [%q]
`, server.URL, marker)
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
	if requests.Load() != 0 {
		t.Fatal("completion contacted the cluster")
	}
}

func TestNamespaceCmdSelectsNamespace(t *testing.T) {
	filename := setupHome(t, newKubeconfig(" {tokenFile: token}"))
	dir := filepath.Dir(filename)
	if err := os.WriteFile(filepath.Join(dir, "token"), []byte("secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	output, err := runCommand(t, namespaceCmd, []string{"team-a"})
	if err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(dir, "team-a.yaml")
	if output != "KUBECONFIGTOUSE:"+generated+"\n" {
		t.Fatalf("unexpected output %q", output)
	}
	content, err := konfig.Load(generated, homedir)
	if err != nil {
		t.Fatal(err)
	}
	if got := content.Contexts[0].Context.Namespace; got != "team-a" {
		t.Fatalf("unexpected namespace %q", got)
	}
	if auth := content.AuthInfos[1].AuthInfo; auth.Token != "secret" || auth.TokenFile != "" {
		t.Fatalf("token file was not inlined: %#v", auth)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0755 {
		t.Fatalf("mode of the user directory changed to %o", info.Mode().Perm())
	}
}

func TestNamespaceCmdRejections(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	external := newKubeconfig(fmt.Sprintf(" {tokenFile: %q}", outside))
	tests := []struct {
		name, content string
		args          []string
		wantErr       error
	}{
		{name: "invalid namespace", content: newKubeconfig(" {}"), args: []string{"../evil"}},
		{name: "invalid namespace without traversal", content: newKubeconfig(" {}"), args: []string{"Team_A"}},
		{name: "missing current context", content: "apiVersion: v1\nkind: Config\n", args: []string{"team-a"}},
		{name: "external file", content: external, args: []string{"team-a"}, wantErr: konfig.ErrExternalFile},
		{name: "exec while listing", content: newKubeconfig(execUser), wantErr: konfig.ErrExecPluginDisabled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := setupHome(t, tt.content)
			_, err := runCommand(t, namespaceCmd, tt.args)
			if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
			entries, err := os.ReadDir(filepath.Dir(filename))
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Fatalf("files were created: %v", entries)
			}
		})
	}
	setupHome(t, external)
	if _, err := runCommand(t, namespaceCmd, []string{"team-a"}, allowExternalFilesFlag); err != nil {
		t.Fatalf("external file refused with opt-in: %v", err)
	}
}
