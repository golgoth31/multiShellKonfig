package konfig

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	"github.com/rs/zerolog/log"
	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

var namespacePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

// ValidateNamespace validates a Kubernetes namespace name.
func ValidateNamespace(namespace string) error {
	if len(namespace) > 63 || !namespacePattern.MatchString(namespace) {
		return fmt.Errorf("invalid namespace %q", namespace)
	}
	return nil
}

// ValidateFileID ensures an ID is a single safe path segment.
func ValidateFileID(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\\`) {
		return fmt.Errorf("invalid file ID %q", id)
	}
	return nil
}

func (k *Konfig) readExternalData(fileDataPath string) ([]byte, error) {
	if fileDataPath == "" || filepath.IsAbs(fileDataPath) {
		return nil, fmt.Errorf("external data path must be relative: %q", fileDataPath)
	}
	homedir, err := os.UserHomeDir()
	if err != nil {
		log.Debug().Err(err).Msg("unable to get home dir")
		return nil, err
	}
	filePath := k.FilePath
	if strings.HasPrefix(filePath, "~/") {
		filePath = filepath.Join(homedir, filePath[2:])
	}
	fileContent, err := securefs.ReadFileWithin(filepath.Dir(filePath), fileDataPath)
	if err != nil {
		log.Debug().Err(err).Msg("unable to read file")
		return nil, err
	}
	return fileContent, nil
}

// Generate builds a kubeconfig without allowing exec credential plugins.
func (k *Konfig) Generate(contextName, contextsPath string) (string, []byte, error) {
	return k.GenerateWithOptions(contextName, contextsPath, false)
}

// GenerateWithOptions builds a kubeconfig and optionally preserves exec credentials.
func (k *Konfig) GenerateWithOptions(contextName, contextsPath string, allowExec bool) (string, []byte, error) {
	if k == nil || k.Content == nil {
		return "", nil, errors.New("kubeconfig content is nil")
	}
	if err := ValidateFileID(k.FileID); err != nil {
		return "", nil, err
	}

	var localContext kubeClientConfig.NamedContext
	contextFound := false
	for _, candidate := range k.Content.Contexts {
		if candidate.Name == contextName {
			localContext = candidate
			contextFound = true
			break
		}
	}
	if !contextFound {
		return "", nil, fmt.Errorf("context %q not found", contextName)
	}
	if localContext.Context.Namespace != "" {
		if err := ValidateNamespace(localContext.Context.Namespace); err != nil {
			return "", nil, err
		}
	}
	localContext.Context.Namespace = ""

	var auth kubeClientConfig.NamedAuthInfo
	authFound := false
	for index := range k.Content.AuthInfos {
		if k.Content.AuthInfos[index].Name != localContext.Context.AuthInfo {
			continue
		}
		auth = k.Content.AuthInfos[index]
		authFound = true
		if auth.AuthInfo.Exec != nil && !allowExec {
			return "", nil, errors.New("exec credential plugin requires explicit opt-in")
		}
		if auth.AuthInfo.TokenFile != "" {
			data, err := k.readExternalData(auth.AuthInfo.TokenFile)
			if err != nil {
				return "", nil, err
			}
			auth.AuthInfo.Token = string(data)
			auth.AuthInfo.TokenFile = ""
		}
		if auth.AuthInfo.ClientCertificate != "" {
			data, err := k.readExternalData(auth.AuthInfo.ClientCertificate)
			if err != nil {
				return "", nil, err
			}
			auth.AuthInfo.ClientCertificateData = data
			auth.AuthInfo.ClientCertificate = ""
		}
		if auth.AuthInfo.ClientKey != "" {
			data, err := k.readExternalData(auth.AuthInfo.ClientKey)
			if err != nil {
				return "", nil, err
			}
			auth.AuthInfo.ClientKeyData = data
			auth.AuthInfo.ClientKey = ""
		}
		break
	}
	if !authFound {
		return "", nil, fmt.Errorf("auth info %q not found", localContext.Context.AuthInfo)
	}

	var cluster kubeClientConfig.NamedCluster
	clusterFound := false
	for index := range k.Content.Clusters {
		if k.Content.Clusters[index].Name != localContext.Context.Cluster {
			continue
		}
		cluster = k.Content.Clusters[index]
		clusterFound = true
		if cluster.Cluster.CertificateAuthority != "" {
			data, err := k.readExternalData(cluster.Cluster.CertificateAuthority)
			if err != nil {
				return "", nil, err
			}
			cluster.Cluster.CertificateAuthorityData = data
			cluster.Cluster.CertificateAuthority = ""
		}
		break
	}
	if !clusterFound {
		return "", nil, fmt.Errorf("cluster %q not found", localContext.Context.Cluster)
	}

	newFile := kubeClientConfig.Config{
		APIVersion:  k.Content.APIVersion,
		Kind:        k.Content.Kind,
		Preferences: k.Content.Preferences,
		Clusters:    []kubeClientConfig.NamedCluster{cluster},
		AuthInfos:   []kubeClientConfig.NamedAuthInfo{auth},
	}
	contextSHAData, err := json.Marshal(newFile)
	if err != nil {
		return "", nil, err
	}
	contextSHA := fmt.Sprintf("%x", sha256.Sum256(contextSHAData))

	if localContext.Context.Namespace == "" {
		localContext.Context.Namespace = "default"
	}
	if err := ValidateNamespace(localContext.Context.Namespace); err != nil {
		return "", nil, err
	}

	hashDir, err := securefs.SecureJoin(contextsPath, filepath.Join(k.FileID, contextSHA))
	if err != nil {
		return "", nil, err
	}
	lastNSPath, err := securefs.SecureJoin(hashDir, "last-namespace")
	if err != nil {
		return "", nil, err
	}
	lastNS, err := os.ReadFile(lastNSPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", nil, err
	}
	if err == nil {
		if err := ValidateNamespace(string(lastNS)); err != nil {
			return "", nil, err
		}
		localContext.Context.Namespace = string(lastNS)
	}
	log.Debug().Msgf("last namespace: %s", lastNS)

	newFile.Contexts = []kubeClientConfig.NamedContext{localContext}
	newFile.CurrentContext = contextName
	outFileData, err := json.Marshal(newFile)
	if err != nil {
		return "", nil, err
	}
	outFileName, err := securefs.SecureJoin(hashDir, localContext.Context.Namespace+".yaml")
	if err != nil {
		return "", nil, err
	}
	return outFileName, outFileData, nil
}
