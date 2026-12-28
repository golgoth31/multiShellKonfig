package konfig

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestGetNSListRejectsMissingCurrentContext(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(filename, []byte("apiVersion: v1\nkind: Config\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := GetNSList(context.Background(), filename, false); err == nil {
		t.Fatal("expected missing current context error")
	}
}

func TestGetNSListRejectsExecWithoutOptIn(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config")
	content := []byte(`apiVersion: v1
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
- name: user
  user:
    exec:
      apiVersion: client.authentication.k8s.io/v1beta1
      command: /bin/sh
      args: ["-c", "exit 99"]
`)
	if err := os.WriteFile(filename, content, 0600); err != nil {
		t.Fatal(err)
	}
	_, _, err := GetNSList(context.Background(), filename, false)
	if !errors.Is(err, errExecPluginDisabled) {
		t.Fatalf("expected errExecPluginDisabled, got %v", err)
	}
}
