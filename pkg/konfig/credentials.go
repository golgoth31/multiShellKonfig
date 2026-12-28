package konfig

import (
	"errors"
	"path/filepath"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

// sanitizeClientConfig inlines credential files after confining them to the
// kubeconfig directory, so client-go never opens an external path itself.
func sanitizeClientConfig(raw *clientcmdapi.Config, configPath, contextName string) error {
	current, ok := raw.Contexts[contextName]
	if !ok || current == nil {
		return nil
	}
	baseDir := filepath.Dir(configPath)
	if cluster := raw.Clusters[current.Cluster]; cluster != nil && cluster.CertificateAuthority != "" {
		data, err := securefs.ReadFileWithin(baseDir, cluster.CertificateAuthority)
		if err != nil {
			return err
		}
		cluster.CertificateAuthorityData = data
		cluster.CertificateAuthority = ""
	}
	auth := raw.AuthInfos[current.AuthInfo]
	if auth == nil {
		return nil
	}
	if auth.ClientCertificate != "" {
		data, err := securefs.ReadFileWithin(baseDir, auth.ClientCertificate)
		if err != nil {
			return err
		}
		auth.ClientCertificateData = data
		auth.ClientCertificate = ""
	}
	if auth.ClientKey != "" {
		data, err := securefs.ReadFileWithin(baseDir, auth.ClientKey)
		if err != nil {
			return err
		}
		auth.ClientKeyData = data
		auth.ClientKey = ""
	}
	if auth.TokenFile != "" {
		data, err := securefs.ReadFileWithin(baseDir, auth.TokenFile)
		if err != nil {
			return err
		}
		auth.Token = string(data)
		auth.TokenFile = ""
	}
	return nil
}

// SanitizeV1Config applies the same credential policy to the external v1 config
// used by the namespace command.
func SanitizeV1Config(content *kubeClientConfig.Config, baseDir string, allowExec bool) error {
	if content == nil {
		return nil
	}
	for _, named := range content.AuthInfos {
		if named.AuthInfo.Exec != nil && !allowExec {
			return errors.New("exec credential plugin requires explicit opt-in")
		}
	}
	for index := range content.Clusters {
		cluster := &content.Clusters[index]
		if cluster.Cluster.CertificateAuthority == "" {
			continue
		}
		data, err := securefs.ReadFileWithin(baseDir, cluster.Cluster.CertificateAuthority)
		if err != nil {
			return err
		}
		cluster.Cluster.CertificateAuthorityData = data
		cluster.Cluster.CertificateAuthority = ""
	}
	for index := range content.AuthInfos {
		auth := &content.AuthInfos[index]
		if auth.AuthInfo.ClientCertificate != "" {
			data, err := securefs.ReadFileWithin(baseDir, auth.AuthInfo.ClientCertificate)
			if err != nil {
				return err
			}
			auth.AuthInfo.ClientCertificateData = data
			auth.AuthInfo.ClientCertificate = ""
		}
		if auth.AuthInfo.ClientKey != "" {
			data, err := securefs.ReadFileWithin(baseDir, auth.AuthInfo.ClientKey)
			if err != nil {
				return err
			}
			auth.AuthInfo.ClientKeyData = data
			auth.AuthInfo.ClientKey = ""
		}
		if auth.AuthInfo.TokenFile != "" {
			data, err := securefs.ReadFileWithin(baseDir, auth.AuthInfo.TokenFile)
			if err != nil {
				return err
			}
			auth.AuthInfo.Token = string(data)
			auth.AuthInfo.TokenFile = ""
		}
	}
	return nil
}
