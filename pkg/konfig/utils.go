package konfig

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	"github.com/rs/zerolog/log"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
	"sigs.k8s.io/yaml"
)

// ResolvePath expands a leading "~/" and returns an absolute path.
func ResolvePath(filePath, homeDir string) (string, error) {
	if strings.HasPrefix(filePath, "~/") {
		filePath = filepath.Join(homeDir, filePath[2:])
	}
	return filepath.Abs(filePath)
}

func Load(filePath, homeDir string) (*kubeClientConfig.Config, error) {
	kubeConfig := kubeClientConfig.Config{}

	filePath, err := ResolvePath(filePath, homeDir)
	if err != nil {
		return &kubeConfig, err
	}

	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		log.Debug().Err(err).Msg("unable to read file")

		return &kubeConfig, err
	}

	if err := yaml.Unmarshal(fileContent, &kubeConfig); err != nil {
		log.Debug().Err(err).Msg("unable to load konfig")

		return &kubeConfig, err
	}

	return &kubeConfig, nil
}

// SaveContextFile saves a generated kubeconfig below baseDir, and records its
// namespace next to it. baseDir must exist and its mode is not changed.
func SaveContextFile(baseDir, fileName string, fileData []byte) error {
	name, err := filepath.Rel(baseDir, fileName)
	if err != nil {
		return err
	}
	if err := securefs.WriteFileAtomic(baseDir, name, fileData, filePerm); err != nil {
		return err
	}
	lastNS := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	lastNSName := filepath.Join(filepath.Dir(name), lastNamespaceFile)
	return securefs.WriteFileAtomic(baseDir, lastNSName, []byte(lastNS), filePerm)
}

// SwitchNamespace copies the kubeconfig at configPath with namespace set on its
// current context, and returns the path of the copy. The copy is written next to
// the original, so relative paths used by other contexts stay valid.
func SwitchNamespace(configPath, homeDir, namespace string, policy CredentialPolicy) (string, error) {
	if err := ValidateNamespace(namespace); err != nil {
		return "", err
	}
	configPath, err := ResolvePath(configPath, homeDir)
	if err != nil {
		return "", err
	}
	content, err := Load(configPath, homeDir)
	if err != nil {
		return "", err
	}
	current, err := CurrentContext(content)
	if err != nil {
		return "", err
	}
	current.Context.Namespace = namespace

	baseDir := filepath.Dir(configPath)
	if err := inlineCurrentCredentials(content, baseDir, policy); err != nil {
		return "", err
	}
	data, err := json.Marshal(content)
	if err != nil {
		return "", err
	}
	filePath := filepath.Join(baseDir, namespace+".yaml")
	return filePath, SaveContextFile(baseDir, filePath, data)
}

// GetNSList returns the current namespace and the namespaces of the cluster.
// The credentials of the current context must comply with policy.
func GetNSList(ctx context.Context, currentKonfigFile string, policy CredentialPolicy) (string, []string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	configPath, err := ResolvePath(currentKonfigFile, homeDir)
	if err != nil {
		return "", nil, err
	}
	content, err := Load(configPath, homeDir)
	if err != nil {
		return "", nil, err
	}
	current, err := CurrentContext(content)
	if err != nil {
		return "", nil, err
	}
	timeout := requestTimeout
	if user := findUser(content, current.Context.AuthInfo); user != nil {
		if err := policy.checkExec(user); err != nil {
			return "", nil, err
		}
		if user.AuthInfo.Exec != nil {
			timeout = execRequestTimeout
		}
	}
	// Inline the files here so that client-go never opens an unchecked path.
	if err := inlineCurrentCredentials(content, filepath.Dir(configPath), policy); err != nil {
		return "", nil, err
	}
	restConfig, err := newRESTConfig(content)
	if err != nil {
		return "", nil, err
	}
	restConfig.Timeout = timeout
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return "", nil, err
	}
	list, err := clientset.CoreV1().Namespaces().List(ctx, metav1.ListOptions{})
	if err != nil {
		return "", nil, err
	}
	namespaces := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		namespaces = append(namespaces, item.Name)
	}
	return current.Context.Namespace, namespaces, nil
}

func newRESTConfig(content *kubeClientConfig.Config) (*rest.Config, error) {
	data, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	return clientcmd.RESTConfigFromKubeConfig(data)
}
