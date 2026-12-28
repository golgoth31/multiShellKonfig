package konfig

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

func TestValidateNamespace(t *testing.T) {
	for _, valid := range []string{"default", "team-a", "a"} {
		if err := ValidateNamespace(valid); err != nil {
			t.Errorf("valid namespace %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "../outside", "/tmp", "team/a", "Team"} {
		if err := ValidateNamespace(invalid); err == nil {
			t.Errorf("invalid namespace %q accepted", invalid)
		}
	}
}

func TestValidateFileID(t *testing.T) {
	for _, valid := range []string{"valid-id", "123e4567-e89b-12d3-a456-426614174000"} {
		if err := ValidateFileID(valid); err != nil {
			t.Errorf("valid ID %q rejected: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", ".", "..", "../outside", "a/b", `a\\b`} {
		if err := ValidateFileID(invalid); err == nil {
			t.Errorf("invalid ID %q accepted", invalid)
		}
	}
}

func TestGenerateRejectsInvalidConfig(t *testing.T) {
	tests := map[string]func(*kubeClientConfig.Config){
		"missing context":   func(c *kubeClientConfig.Config) { c.Contexts = nil },
		"missing auth info": func(c *kubeClientConfig.Config) { c.AuthInfos = nil },
		"missing cluster":   func(c *kubeClientConfig.Config) { c.Clusters = nil },
		"invalid namespace": func(c *kubeClientConfig.Config) { c.Contexts[0].Context.Namespace = "../outside" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			content := newCredentialConfig()
			k := &Konfig{FileID: "valid-id", Content: content}
			if _, _, err := k.Generate("test", t.TempDir(), CredentialPolicy{}); err != nil {
				t.Fatalf("valid config rejected: %v", err)
			}
			mutate(content)
			if _, _, err := k.Generate("test", t.TempDir(), CredentialPolicy{}); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestGenerateExecOptIn(t *testing.T) {
	content := newCredentialConfig()
	content.AuthInfos[0].AuthInfo.Exec = &kubeClientConfig.ExecConfig{Command: "/bin/sh"}
	k := &Konfig{FileID: "valid-id", Content: content}
	if _, _, err := k.Generate("test", t.TempDir(), CredentialPolicy{}); !errors.Is(err, ErrExecPluginDisabled) {
		t.Fatalf("expected ErrExecPluginDisabled, got %v", err)
	}
	_, data, err := k.Generate("test", t.TempDir(), CredentialPolicy{AllowExec: true})
	if err != nil {
		t.Fatal(err)
	}
	var generated kubeClientConfig.Config
	if err := json.Unmarshal(data, &generated); err != nil {
		t.Fatal(err)
	}
	if generated.AuthInfos[0].AuthInfo.Exec == nil {
		t.Fatal("exec credentials were not preserved with explicit opt-in")
	}
}

func TestValidateNamespaceLength(t *testing.T) {
	if err := ValidateNamespace(strings.Repeat("a", 63)); err != nil {
		t.Errorf("63 characters rejected: %v", err)
	}
	if err := ValidateNamespace(strings.Repeat("a", 64)); err == nil {
		t.Error("64 characters accepted")
	}
}

func TestLastNamespaceRoundTrip(t *testing.T) {
	contextsPath := t.TempDir()
	k := &Konfig{FileID: "valid-id", Content: newCredentialConfig()}
	generatedPath := func() string {
		t.Helper()
		filePath, data, err := k.Generate("test", contextsPath, CredentialPolicy{})
		if err != nil {
			t.Fatal(err)
		}
		if err := SaveContextFile(contextsPath, filePath, data); err != nil {
			t.Fatal(err)
		}
		return filePath
	}
	first := generatedPath()
	if filepath.Base(first) != "default.yaml" {
		t.Fatalf("unexpected first path %s", first)
	}
	dir := filepath.Dir(first)
	if err := SaveContextFile(dir, filepath.Join(dir, "team-a.yaml"), []byte("{}")); err != nil {
		t.Fatal(err)
	}
	if got := generatedPath(); got != filepath.Join(dir, "team-a.yaml") {
		t.Fatalf("last namespace not restored: %s", got)
	}
	for _, invalid := range []string{"Foo", "../outside", ""} {
		if err := os.WriteFile(filepath.Join(dir, "last-namespace"), []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if got := generatedPath(); got != first {
			t.Fatalf("invalid namespace %q: expected fallback to default, got %s", invalid, got)
		}
	}
}
