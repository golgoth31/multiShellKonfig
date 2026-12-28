package namespace

import (
	"context"
	"errors"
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

// GetNsList lists namespaces with the caller's context and credential policy.
func (ns *Namespace) GetNsList(ctx context.Context, policy konfig.CredentialPolicy) (string, []string, error) {
	log.Debug().Msgf("found config: %s", ns.CurKubeConfig)
	return konfig.GetNSList(ctx, ns.CurKubeConfig, policy)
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
	current, err := konfig.CurrentContext(kubeConfig)
	if err != nil {
		return "", err
	}
	return current.Context.Namespace, nil
}
