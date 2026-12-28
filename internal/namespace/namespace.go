package namespace

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	"github.com/rs/zerolog/log"
)

var (
	errKubeConfig = errors.New("context not set")
)

func New(curKubeConfig string) (Namespace, error) {
	if curKubeConfig == "" {
		return Namespace{}, errKubeConfig
	}

	return Namespace{
		CurKubeConfig: curKubeConfig,
	}, nil
}

// GetNsList lists namespaces with the caller's context and exec policy.
func (ns *Namespace) GetNsList(ctx context.Context, allowExec bool) (string, []string, error) {
	log.Debug().Msgf("found config: %s", ns.CurKubeConfig)
	return konfig.GetNSList(ctx, ns.CurKubeConfig, allowExec)
}

// CurrentNamespace reads the current namespace without contacting the cluster.
func (ns *Namespace) CurrentNamespace() (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	kubeConfig, err := konfig.Load(ns.CurKubeConfig, homeDir)
	if err != nil {
		return "", err
	}
	for _, candidate := range kubeConfig.Contexts {
		if candidate.Name == kubeConfig.CurrentContext {
			return candidate.Context.Namespace, nil
		}
	}
	return "", fmt.Errorf("current context %q not found", kubeConfig.CurrentContext)
}
