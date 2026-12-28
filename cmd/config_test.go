package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigPropagatesReadError(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgFile, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	readFailure := errors.New("read failed")
	_, err := loadConfig(cfgFile, t.TempDir(), func(string) ([]byte, error) {
		return nil, readFailure
	})
	if !errors.Is(err, readFailure) {
		t.Fatalf("expected read failure, got %v", err)
	}
	content, readErr := os.ReadFile(cfgFile)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(content) != "original" {
		t.Fatalf("configuration overwritten: %q", content)
	}
}

func TestLoadConfigCreatesDefaultThroughSymlinkedParent(t *testing.T) {
	home := t.TempDir()
	mustSymlink(t, t.TempDir(), filepath.Join(home, ".kube"))
	cfgDir := filepath.Join(home, ".kube", "msk")
	cfgFile := filepath.Join(cfgDir, "config.yaml")
	contexts := filepath.Join(cfgDir, "contexts")

	created, err := loadConfig(cfgFile, contexts, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadConfig(cfgFile, contexts, os.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Konfigs) != 1 || len(reloaded.Konfigs) != 1 || created.Konfigs[0] != reloaded.Konfigs[0] {
		t.Fatalf("default configuration not persisted: %v, %v", created, reloaded)
	}
	for _, dir := range []string{cfgDir, contexts} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0700 {
			t.Fatalf("%s: unexpected mode %o", dir, info.Mode().Perm())
		}
	}
}

func TestLoadConfigKeepsMalformedFile(t *testing.T) {
	cfgFile := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgFile, []byte("kubeConfigs: ["), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadConfig(cfgFile, filepath.Join(filepath.Dir(cfgFile), "contexts"), os.ReadFile); err == nil {
		t.Fatal("expected a parsing error")
	}
	if got := string(mustReadFile(t, cfgFile)); got != "kubeConfigs: [" {
		t.Fatalf("configuration overwritten: %q", got)
	}
}
