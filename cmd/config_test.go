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
