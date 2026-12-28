package cmd

import (
	"testing"

	"github.com/golgoth31/multiShellKonfig/internal/config"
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
