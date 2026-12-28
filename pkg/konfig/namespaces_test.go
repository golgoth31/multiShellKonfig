package konfig

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
)

func TestGetNSListRejectsZeroByteConfig(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(filename, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := GetNSList(context.Background(), filename, CredentialPolicy{}); err == nil {
		t.Fatal("expected zero-byte config error")
	}
}

func TestGetNSListRejectsMissingCurrentContext(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(filename, []byte("apiVersion: v1\nkind: Config\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := GetNSList(context.Background(), filename, CredentialPolicy{}); err == nil {
		t.Fatal("expected missing current context error")
	}
}

func newNamespaceServer(t *testing.T) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"NamespaceList","apiVersion":"v1","metadata":{},"items":[]}`))
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func TestGetNSListRejectsOutsideTokenFile(t *testing.T) {
	server, requests := newNamespaceServer(t)
	outside := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(t.TempDir(), "config")
	content := fmt.Sprintf(`apiVersion: v1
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
    server: %s
users:
- name: user
  user:
    tokenFile: %s
`, server.URL, outside)
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := GetNSList(context.Background(), filename, CredentialPolicy{}); !errors.Is(err, ErrExternalFile) {
		t.Fatalf("expected ErrExternalFile, got %v", err)
	}
	if requests.Load() != 0 {
		t.Fatal("network request occurred before credential validation")
	}
}

func TestGetNSListInlinesRelativeTokenFile(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			t.Errorf("unexpected authorization header %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"NamespaceList","apiVersion":"v1","metadata":{},"items":[{"metadata":{"name":"team-a"}},{"metadata":{"name":"team-b"}}]}`))
	}))
	defer server.Close()
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "token"), []byte("secret\n"), 0600); err != nil {
		t.Fatal(err)
	}
	filename := filepath.Join(base, "config")
	content := fmt.Sprintf(`apiVersion: v1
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
    server: %s
    insecure-skip-tls-verify: true
users:
- name: user
  user:
    tokenFile: token
`, server.URL)
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	_, namespaces, err := GetNSList(context.Background(), filename, CredentialPolicy{})
	if err != nil {
		t.Fatalf("relative token file rejected: %v", err)
	}
	if !slices.Equal(namespaces, []string{"team-a", "team-b"}) {
		t.Fatalf("unexpected namespaces %v", namespaces)
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := GetNSList(canceled, filename, CredentialPolicy{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("caller cancellation ignored: %v", err)
	}
}

func TestGetNSListAllowsAnonymousConfig(t *testing.T) {
	server, requests := newNamespaceServer(t)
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
    server: %s
`, server.URL)
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := GetNSList(context.Background(), filename, CredentialPolicy{}); err != nil {
		t.Fatalf("anonymous config rejected: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("expected one request, got %d", requests.Load())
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
	_, _, err := GetNSList(context.Background(), filename, CredentialPolicy{})
	if !errors.Is(err, ErrExecPluginDisabled) {
		t.Fatalf("expected ErrExecPluginDisabled, got %v", err)
	}
}

func TestGetNSListExecOptInControlsProcess(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"NamespaceList","apiVersion":"v1","metadata":{},"items":[]}`))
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
	if _, _, err := GetNSList(context.Background(), filename, CredentialPolicy{}); !errors.Is(err, ErrExecPluginDisabled) {
		t.Fatalf("expected exec opt-in error, got %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("exec plugin ran without opt-in: %v", err)
	}
	_, _, _ = GetNSList(context.Background(), filename, CredentialPolicy{AllowExec: true})
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("exec plugin did not run with opt-in: %v", err)
	}
}
