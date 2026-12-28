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

// Generate builds a kubeconfig with the strictest credential policy.
func (k *Konfig) Generate(contextName, contextsPath string) (string, []byte, error) {
	return k.GenerateWithPolicy(contextName, contextsPath, CredentialPolicy{})
}

// GenerateWithPolicy builds a kubeconfig holding only contextName and returns
// the path to save it to, below contextsPath. Credential files, including
// tokenFile, are inlined as a snapshot: after a token rotation, the context
// must be selected again.
func (k *Konfig) GenerateWithPolicy(contextName, contextsPath string, policy CredentialPolicy) (string, []byte, error) {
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

	sourceUser := findUser(k.Content, localContext.Context.AuthInfo)
	if sourceUser == nil {
		return "", nil, fmt.Errorf("auth info %q not found", localContext.Context.AuthInfo)
	}
	sourceCluster := findCluster(k.Content, localContext.Context.Cluster)
	if sourceCluster == nil {
		return "", nil, fmt.Errorf("cluster %q not found", localContext.Context.Cluster)
	}
	// Work on copies so that inlined secrets do not leak into k.Content.
	user, cluster := *sourceUser, *sourceCluster
	if err := policy.checkExec(&user); err != nil {
		return "", nil, err
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	filePath, err := ResolvePath(k.FilePath, homeDir)
	if err != nil {
		return "", nil, err
	}
	baseDir := filepath.Dir(filePath)
	if err := policy.inlineUser(&user, baseDir); err != nil {
		return "", nil, err
	}
	if err := policy.inlineCluster(&cluster, baseDir); err != nil {
		return "", nil, err
	}

	newFile := kubeClientConfig.Config{
		APIVersion:  k.Content.APIVersion,
		Kind:        k.Content.Kind,
		Preferences: k.Content.Preferences,
		Clusters:    []kubeClientConfig.NamedCluster{cluster},
		AuthInfos:   []kubeClientConfig.NamedAuthInfo{user},
	}
	contextSHAData, err := json.Marshal(newFile)
	if err != nil {
		return "", nil, err
	}
	contextDir := filepath.Join(k.FileID, fmt.Sprintf("%x", sha256.Sum256(contextSHAData)))

	localContext.Context.Namespace, err = lastNamespace(contextsPath, contextDir)
	if err != nil {
		return "", nil, err
	}
	newFile.Contexts = []kubeClientConfig.NamedContext{localContext}
	newFile.CurrentContext = contextName
	outFileData, err := json.Marshal(newFile)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(contextsPath, contextDir, localContext.Context.Namespace+".yaml"), outFileData, nil
}

// lastNamespace returns the namespace last used in contextDir. It is only a
// cached preference, so a missing or invalid value falls back to the default.
func lastNamespace(contextsPath, contextDir string) (string, error) {
	name := filepath.Join(contextDir, lastNamespaceFile)
	data, err := securefs.ReadFileWithin(contextsPath, name)
	if errors.Is(err, fs.ErrNotExist) {
		return defaultNamespace, nil
	}
	if err != nil {
		return "", err
	}
	namespace := string(data)
	if err := ValidateNamespace(namespace); err != nil {
		log.Warn().Err(err).Msgf("ignoring %s, using namespace %q", filepath.Join(contextsPath, name), defaultNamespace)
		return defaultNamespace, nil
	}
	log.Debug().Msgf("last namespace: %s", namespace)
	return namespace, nil
}
