package context

import (
	"testing"

	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
	kubeClientConfig "k8s.io/client-go/tools/clientcmd/api/v1"
)

func TestResolveContextWithAtSigns(t *testing.T) {
	namedContext := kubeClientConfig.NamedContext{Name: "context@one"}
	kubeConfig := &kubeClientConfig.Config{Contexts: []kubeClientConfig.NamedContext{namedContext}}
	unit := &konfig.Konfig{FileID: "id", FilePath: "/tmp/config@one.yaml", Content: kubeConfig}
	ctx := &Context{KonfigList: []*konfig.Konfig{unit}}
	selection := "context@one@/tmp/config@one.yaml"
	unit, name, err := ctx.ResolveContext(selection)
	if err != nil {
		t.Fatal(err)
	}
	if unit.FileID != "id" || name != "context@one" {
		t.Fatalf("wrong resolution: %#v %q", unit, name)
	}
	if _, _, err := ctx.ResolveContext("context@one"); err == nil {
		t.Fatal("expected an error without the kubeconfig path")
	}
}
