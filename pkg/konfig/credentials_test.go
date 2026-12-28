package konfig

import (
	"os"
	"path/filepath"
	"testing"

	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

func TestSanitizeV1ConfigRejectsExecWithoutOptIn(t *testing.T) {
	content := &kubeClientConfig.Config{AuthInfos: []kubeClientConfig.NamedAuthInfo{{
		Name: "user", AuthInfo: kubeClientConfig.AuthInfo{Exec: &kubeClientConfig.ExecConfig{Command: "/bin/sh"}},
	}}}
	if err := SanitizeV1Config(content, t.TempDir(), false); err == nil {
		t.Fatal("expected exec opt-in rejection")
	}
}

func TestSanitizeV1ConfigRejectsOutsideTokenFile(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(outside, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	content := &kubeClientConfig.Config{AuthInfos: []kubeClientConfig.NamedAuthInfo{{
		Name: "user", AuthInfo: kubeClientConfig.AuthInfo{TokenFile: outside},
	}}}
	if err := SanitizeV1Config(content, t.TempDir(), false); err == nil {
		t.Fatal("expected outside token file rejection")
	}
}

func TestSanitizeV1ConfigInlinesTokenFile(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "token"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	content := &kubeClientConfig.Config{AuthInfos: []kubeClientConfig.NamedAuthInfo{{
		Name: "user", AuthInfo: kubeClientConfig.AuthInfo{TokenFile: "token"},
	}}}
	if err := SanitizeV1Config(content, base, false); err != nil {
		t.Fatal(err)
	}
	auth := content.AuthInfos[0].AuthInfo
	if auth.TokenFile != "" || auth.Token != "secret" {
		t.Fatalf("token file was not inlined: %#v", auth)
	}
}
