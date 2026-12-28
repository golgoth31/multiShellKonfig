package cmd

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/golgoth31/multiShellKonfig/internal/config"
	"github.com/golgoth31/multiShellKonfig/pkg/konfig"
)

func TestContextCmdNoContextsReturnsError(t *testing.T) {
	oldCfgData, oldHome, oldContexts, oldNoID := cfgData, homedir, cfgContextsPath, noID
	defer func() {
		cfgData, homedir, cfgContextsPath, noID = oldCfgData, oldHome, oldContexts, oldNoID
	}()
	cfgData = config.Konfigs{}
	homedir = t.TempDir()
	cfgContextsPath = t.TempDir()
	noID = true
	if contextCmd.RunE == nil {
		t.Fatal("expected context command to use RunE")
	}
	if err := contextCmd.RunE(contextCmd, nil); err == nil {
		t.Fatal("expected an error when no contexts are available")
	}
}

func TestContextCmdExecOptIn(t *testing.T) {
	selection := "test@" + setupHome(t, newKubeconfig(execUser))

	output, err := runCommand(t, contextCmd, []string{selection})
	if !errors.Is(err, konfig.ErrExecPluginDisabled) {
		t.Fatalf("expected ErrExecPluginDisabled, got %v", err)
	}
	entries, readErr := os.ReadDir(cfgContextsPath)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if output != "" || len(entries) != 0 {
		t.Fatalf("refused context left output %q and files %v", output, entries)
	}

	output, err = runCommand(t, contextCmd, []string{selection}, allowExecFlag)
	if err != nil {
		t.Fatal(err)
	}
	generated := strings.TrimSpace(strings.TrimPrefix(output, "KUBECONFIGTOUSE:"))
	if _, err := os.Stat(generated); err != nil {
		t.Fatalf("generated file missing: %v", err)
	}

	// Selecting a namespace by name runs no plugin, so it needs no flag.
	t.Setenv("KUBECONFIG", generated)
	if _, err := runCommand(t, namespaceCmd, []string{"team-a"}); err != nil {
		t.Fatalf("namespace selection refused after --allow-exec: %v", err)
	}
}

func TestContextCmdRequiresRequestID(t *testing.T) {
	selection := "test@" + setupHome(t, newKubeconfig(" {}"))
	noID = false
	t.Setenv("MSK_REQID", "")
	if _, err := runCommand(t, contextCmd, []string{selection}); !errors.Is(err, errNoReqID) {
		t.Fatalf("expected errNoReqID, got %v", err)
	}
}
