package konfig

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/golgoth31/multiShellKonfig/internal/securefs"
	"github.com/rs/zerolog/log"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
	"sigs.k8s.io/yaml"
)

func Load(filePath, homeDir string) (*kubeClientConfig.Config, error) {
	kubeConfig := kubeClientConfig.Config{}

	if strings.HasPrefix(filePath, "~/") {
		filePath = filepath.Join(homeDir, filePath[2:])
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

func SaveContextFile(fileName string, fileData []byte) error {
	if err := securefs.EnsureDir(filepath.Dir(fileName)); err != nil {
		return err
	}
	lastNS := strings.TrimSuffix(filepath.Base(fileName), filepath.Ext(fileName))
	if err := securefs.WriteFileAtomic(fileName, fileData, filePerm); err != nil {
		return err
	}
	lastNSPath := filepath.Join(filepath.Dir(fileName), "last-namespace")
	return securefs.WriteFileAtomic(lastNSPath, []byte(lastNS), filePerm)
}

var errExecPluginDisabled = errors.New("exec credential plugin requires --allow-exec")

// GetNSList lists namespaces with a bounded context and explicit exec opt-in.
func GetNSList(ctx context.Context, currentKonfigFile string, allowExec bool) (string, []string, error) {
	configPath := currentKonfigFile
	if strings.HasPrefix(configPath, "~/") {
		homeDir, err := os.UserHomeDir()
		if err != nil {
			return "", nil, err
		}
		configPath = filepath.Join(homeDir, configPath[2:])
	}
	raw, err := clientcmd.LoadFromFile(configPath)
	if err != nil {
		return "", nil, err
	}
	current, ok := raw.Contexts[raw.CurrentContext]
	if !ok || current == nil {
		return "", nil, fmt.Errorf("current context %q not found", raw.CurrentContext)
	}
	if auth := raw.AuthInfos[current.AuthInfo]; auth != nil && auth.Exec != nil && !allowExec {
		return "", nil, errExecPluginDisabled
	}
	if err := sanitizeClientConfig(raw, configPath, raw.CurrentContext); err != nil {
		return "", nil, err
	}
	restConfig, err := clientcmd.NewDefaultClientConfig(*raw, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		return "", nil, err
	}
	restConfig.Timeout = 10 * time.Second
	requestCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	clientset, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		return "", nil, err
	}
	list, err := clientset.CoreV1().Namespaces().List(requestCtx, metav1.ListOptions{})
	if err != nil {
		return "", nil, err
	}
	namespaces := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		namespaces = append(namespaces, item.Name)
	}
	return current.Namespace, namespaces, nil
}
