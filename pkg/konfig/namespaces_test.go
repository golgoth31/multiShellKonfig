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

// writeKubeconfig writes dir/config, whose current context uses server with the
// given user, in YAML flow style. An empty user makes the context anonymous.
func writeKubeconfig(t *testing.T, dir, server, user string) string {
	t.Helper()
	contextUser, users := "", ""
	if user != "" {
		contextUser = ", user: user"
		users = fmt.Sprintf("users: [{name: user, user: %s}]\n", user)
	}
	content := fmt.Sprintf(`apiVersion: v1
kind: Config
current-context: test
contexts: [{name: test, context: {cluster: cluster, namespace: default%s}}]
clusters: [{name: cluster, cluster: {server: %q, insecure-skip-tls-verify: true}}]
%s`, contextUser, server, users)
	filename := filepath.Join(dir, "config")
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return filename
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
	filename := writeKubeconfig(t, t.TempDir(), server.URL, fmt.Sprintf("{tokenFile: %q}", outside))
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
	filename := writeKubeconfig(t, base, server.URL, "{tokenFile: token}")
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
	filename := writeKubeconfig(t, t.TempDir(), server.URL, "")
	if _, _, err := GetNSList(context.Background(), filename, CredentialPolicy{}); err != nil {
		t.Fatalf("anonymous config rejected: %v", err)
	}
	if requests.Load() != 1 {
		t.Fatalf("expected one request, got %d", requests.Load())
	}
}

func TestGetNSListExecOptInControlsProcess(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"kind":"NamespaceList","apiVersion":"v1","metadata":{},"items":[]}`))
	}))
	defer server.Close()
	marker := filepath.Join(t.TempDir(), "executed")
	filename := writeKubeconfig(t, t.TempDir(), server.URL, fmt.Sprintf(
		"{exec: {apiVersion: client.authentication.k8s.io/v1beta1, command: /usr/bin/touch, args: [%q]}}", marker))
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
