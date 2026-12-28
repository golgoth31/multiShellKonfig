package konfig

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

func newCredentialConfig() *kubeClientConfig.Config {
	return &kubeClientConfig.Config{
		CurrentContext: "test",
		Contexts: []kubeClientConfig.NamedContext{{
			Name: "test", Context: kubeClientConfig.Context{AuthInfo: "user", Cluster: "cluster"},
		}},
		AuthInfos: []kubeClientConfig.NamedAuthInfo{{Name: "user"}},
		Clusters:  []kubeClientConfig.NamedCluster{{Name: "cluster"}},
	}
}

// credentialFields lists every file reference, with the field expected to
// receive its content.
var credentialFields = []struct {
	name   string
	set    func(*kubeClientConfig.Config, string)
	inline func(*kubeClientConfig.Config) (file, data string)
}{
	{
		name: "certificate-authority",
		set:  func(c *kubeClientConfig.Config, f string) { c.Clusters[0].Cluster.CertificateAuthority = f },
		inline: func(c *kubeClientConfig.Config) (string, string) {
			return c.Clusters[0].Cluster.CertificateAuthority, string(c.Clusters[0].Cluster.CertificateAuthorityData)
		},
	},
	{
		name: "client-certificate",
		set:  func(c *kubeClientConfig.Config, f string) { c.AuthInfos[0].AuthInfo.ClientCertificate = f },
		inline: func(c *kubeClientConfig.Config) (string, string) {
			return c.AuthInfos[0].AuthInfo.ClientCertificate, string(c.AuthInfos[0].AuthInfo.ClientCertificateData)
		},
	},
	{
		name: "client-key",
		set:  func(c *kubeClientConfig.Config, f string) { c.AuthInfos[0].AuthInfo.ClientKey = f },
		inline: func(c *kubeClientConfig.Config) (string, string) {
			return c.AuthInfos[0].AuthInfo.ClientKey, string(c.AuthInfos[0].AuthInfo.ClientKeyData)
		},
	},
	{
		name: "tokenFile",
		set:  func(c *kubeClientConfig.Config, f string) { c.AuthInfos[0].AuthInfo.TokenFile = f },
		inline: func(c *kubeClientConfig.Config) (string, string) {
			return c.AuthInfos[0].AuthInfo.TokenFile, c.AuthInfos[0].AuthInfo.Token
		},
	},
}

func TestCredentialFilesAreInlinedAndConfined(t *testing.T) {
	base := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret")
	inside := filepath.Join(base, "secret")
	for _, filename := range []string{inside, outside} {
		if err := os.WriteFile(filename, []byte("content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	relativeOutside, err := filepath.Rel(base, outside)
	if err != nil {
		t.Fatal(err)
	}

	// Both entry points must apply the same rules.
	entryPoints := map[string]func(*kubeClientConfig.Config, CredentialPolicy) (*kubeClientConfig.Config, error){
		"generate": func(c *kubeClientConfig.Config, policy CredentialPolicy) (*kubeClientConfig.Config, error) {
			k := &Konfig{FileID: "id", FilePath: filepath.Join(base, "config"), Content: c}
			_, data, err := k.GenerateWithPolicy("test", t.TempDir(), policy)
			if err != nil {
				return nil, err
			}
			var generated kubeClientConfig.Config
			return &generated, json.Unmarshal(data, &generated)
		},
		"current": func(c *kubeClientConfig.Config, policy CredentialPolicy) (*kubeClientConfig.Config, error) {
			return c, InlineCurrentCredentials(c, base, policy)
		},
	}
	targets := []struct {
		name, target string
		external     bool
	}{
		{name: "relative", target: "secret"},
		{name: "absolute inside", target: inside},
		{name: "absolute outside", target: outside, external: true},
		{name: "traversal", target: relativeOutside, external: true},
		{name: "link outside", target: "link", external: true},
	}
	for entryName, run := range entryPoints {
		for _, field := range credentialFields {
			for _, tt := range targets {
				t.Run(entryName+"/"+field.name+"/"+tt.name, func(t *testing.T) {
					content := newCredentialConfig()
					field.set(content, tt.target)
					policy := CredentialPolicy{}
					if tt.external {
						if _, err := run(content, policy); !errors.Is(err, ErrExternalFile) {
							t.Fatalf("expected ErrExternalFile, got %v", err)
						}
						policy.AllowExternalFiles = true
					}
					got, err := run(content, policy)
					if err != nil {
						t.Fatal(err)
					}
					if file, data := field.inline(got); file != "" || data != "content" {
						t.Fatalf("not inlined: file %q, data %q", file, data)
					}
				})
			}
		}
	}
}

func TestTokenFileIsTrimmedAndNotEmpty(t *testing.T) {
	base := t.TempDir()
	filename := filepath.Join(base, "token")
	for content, want := range map[string]string{"secret\n": "secret", "secret\r\n": "secret", "\n": "", "": ""} {
		if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		config := newCredentialConfig()
		config.AuthInfos[0].AuthInfo.TokenFile = "token"
		err := InlineCurrentCredentials(config, base, CredentialPolicy{})
		if (err != nil) != (want == "") {
			t.Errorf("content %q: unexpected error %v", content, err)
		}
		if got := config.AuthInfos[0].AuthInfo.Token; got != want {
			t.Errorf("content %q: expected token %q, got %q", content, want, got)
		}
	}
}

func TestInlineCurrentCredentialsIgnoresOtherContexts(t *testing.T) {
	content := newCredentialConfig()
	other := kubeClientConfig.NamedAuthInfo{Name: "other", AuthInfo: kubeClientConfig.AuthInfo{
		ClientKey: "/missing/key",
		Exec:      &kubeClientConfig.ExecConfig{Command: "/bin/sh"},
	}}
	content.AuthInfos = append(content.AuthInfos, other)
	if err := InlineCurrentCredentials(content, t.TempDir(), CredentialPolicy{}); err != nil {
		t.Fatalf("unrelated user blocked the current context: %v", err)
	}
	if got := content.AuthInfos[1].AuthInfo; got.ClientKey != "/missing/key" || got.Exec == nil {
		t.Fatalf("unrelated user was changed: %#v", got)
	}
}
