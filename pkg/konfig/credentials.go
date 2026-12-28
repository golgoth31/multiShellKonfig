package konfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

var (
	// ErrExecPluginDisabled indicates that a user needs an exec credential
	// plugin that was not explicitly allowed.
	ErrExecPluginDisabled = errors.New("exec credential plugin is disabled, pass --allow-exec to allow it")
	// ErrExternalFile indicates that a credential file is outside the
	// kubeconfig directory and was not explicitly allowed.
	ErrExternalFile = errors.New("file is outside the kubeconfig directory, pass --allow-external-files to allow it")
)

// CredentialPolicy lists the risky credential sources a kubeconfig may use.
// The zero value refuses all of them.
type CredentialPolicy struct {
	// AllowExec accepts exec credential plugins, which run local commands.
	AllowExec bool
	// AllowExternalFiles accepts credential files outside the kubeconfig directory.
	AllowExternalFiles bool
}

func (p CredentialPolicy) checkExec(user *kubeClientConfig.NamedAuthInfo) error {
	if user.AuthInfo.Exec != nil && !p.AllowExec {
		return fmt.Errorf("user %q: %w", user.Name, ErrExecPluginDisabled)
	}
	return nil
}

func (p CredentialPolicy) readFile(baseDir, target string) ([]byte, error) {
	if p.AllowExternalFiles {
		if !filepath.IsAbs(target) {
			target = filepath.Join(baseDir, target)
		}
		return os.ReadFile(target)
	}
	data, err := securefs.ReadFileWithin(baseDir, target)
	if errors.Is(err, securefs.ErrOutsideBase) {
		return nil, fmt.Errorf("%s: %w", target, ErrExternalFile)
	}
	return data, err
}

// inlineFile replaces a file reference by the file content. An empty reference
// is left alone.
func (p CredentialPolicy) inlineFile(baseDir, field string, file *string, data *[]byte) error {
	if *file == "" {
		return nil
	}
	content, err := p.readFile(baseDir, *file)
	if err != nil {
		return fmt.Errorf("%s: %w", field, err)
	}
	*data = content
	*file = ""
	return nil
}

func (p CredentialPolicy) inlineCluster(cluster *kubeClientConfig.NamedCluster, baseDir string) error {
	err := p.inlineFile(baseDir, "certificate-authority",
		&cluster.Cluster.CertificateAuthority, &cluster.Cluster.CertificateAuthorityData)
	if err != nil {
		return fmt.Errorf("cluster %q: %w", cluster.Name, err)
	}
	return nil
}

func (p CredentialPolicy) inlineUser(user *kubeClientConfig.NamedAuthInfo, baseDir string) error {
	auth := &user.AuthInfo
	if err := p.inlineFile(baseDir, "client-certificate", &auth.ClientCertificate, &auth.ClientCertificateData); err != nil {
		return fmt.Errorf("user %q: %w", user.Name, err)
	}
	if err := p.inlineFile(baseDir, "client-key", &auth.ClientKey, &auth.ClientKeyData); err != nil {
		return fmt.Errorf("user %q: %w", user.Name, err)
	}
	if auth.TokenFile == "" {
		return nil
	}
	var data []byte
	tokenFile := auth.TokenFile
	if err := p.inlineFile(baseDir, "tokenFile", &auth.TokenFile, &data); err != nil {
		return fmt.Errorf("user %q: %w", user.Name, err)
	}
	// Like client-go, ignore the trailing newline most tools write: it would
	// make the Authorization header invalid.
	auth.Token = strings.TrimSpace(string(data))
	if auth.Token == "" {
		return fmt.Errorf("user %q: tokenFile: %s is empty", user.Name, tokenFile)
	}
	return nil
}

// CurrentContext returns the entry selected by current-context. The pointer
// refers to content, so changes made through it are kept.
func CurrentContext(content *kubeClientConfig.Config) (*kubeClientConfig.NamedContext, error) {
	current := findContext(content, content.CurrentContext)
	if current == nil {
		return nil, fmt.Errorf("current context %q not found", content.CurrentContext)
	}
	return current, nil
}

// inlineCurrentCredentials inlines the credential files used by the current
// context, resolved against baseDir. Entries used only by other contexts are
// left untouched. It does not check exec plugins, because it runs none.
func inlineCurrentCredentials(content *kubeClientConfig.Config, baseDir string, policy CredentialPolicy) error {
	current, err := CurrentContext(content)
	if err != nil {
		return err
	}
	if cluster := findCluster(content, current.Context.Cluster); cluster != nil {
		if err := policy.inlineCluster(cluster, baseDir); err != nil {
			return err
		}
	}
	if user := findUser(content, current.Context.AuthInfo); user != nil {
		return policy.inlineUser(user, baseDir)
	}
	return nil
}

func findContext(content *kubeClientConfig.Config, name string) *kubeClientConfig.NamedContext {
	for index := range content.Contexts {
		if content.Contexts[index].Name == name {
			return &content.Contexts[index]
		}
	}
	return nil
}

func findCluster(content *kubeClientConfig.Config, name string) *kubeClientConfig.NamedCluster {
	for index := range content.Clusters {
		if content.Clusters[index].Name == name {
			return &content.Clusters[index]
		}
	}
	return nil
}

func findUser(content *kubeClientConfig.Config, name string) *kubeClientConfig.NamedAuthInfo {
	for index := range content.AuthInfos {
		if content.AuthInfos[index].Name == name {
			return &content.AuthInfos[index]
		}
	}
	return nil
}
