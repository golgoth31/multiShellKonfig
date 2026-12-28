package konfig

import (
	"os"
	"path/filepath"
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

func TestGenerateRejectsMissingContext(t *testing.T) {
	k := &Konfig{FileID: "valid-id", Content: &kubeClientConfig.Config{}}
	if _, _, err := k.Generate("missing", t.TempDir()); err == nil {
		t.Fatal("expected missing context error")
	}
}

func TestGenerateRejectsMissingAuthInfo(t *testing.T) {
	content := &kubeClientConfig.Config{Contexts: []kubeClientConfig.NamedContext{{
		Name: "test", Context: kubeClientConfig.Context{AuthInfo: "missing"},
	}}}
	k := &Konfig{FileID: "valid-id", Content: content}
	if _, _, err := k.Generate("test", t.TempDir()); err == nil {
		t.Fatal("expected missing authinfo error")
	}
}

func TestGenerateRejectsMissingCluster(t *testing.T) {
	content := &kubeClientConfig.Config{
		Contexts: []kubeClientConfig.NamedContext{{
			Name: "test", Context: kubeClientConfig.Context{AuthInfo: "user", Cluster: "missing"},
		}},
		AuthInfos: []kubeClientConfig.NamedAuthInfo{{Name: "user"}},
	}
	k := &Konfig{FileID: "valid-id", Content: content}
	if _, _, err := k.Generate("test", t.TempDir()); err == nil {
		t.Fatal("expected missing cluster error")
	}
}

func TestReadExternalDataRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	relative, err := filepath.Rel(base, outside)
	if err != nil {
		t.Fatal(err)
	}
	k := &Konfig{FilePath: filepath.Join(base, "config")}
	if _, err := k.readExternalData(relative); err == nil {
		t.Fatal("expected external path traversal rejection")
	}
}
