package cmd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteCommandResultRejectsArbitraryPath(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "result")
	if err := writeCommandResult(outside, "/tmp/config"); err == nil {
		t.Fatal("expected arbitrary request path rejection")
	}
	if _, err := os.Stat(outside); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("outside file was created: %v", err)
	}
}

func TestNewRequestFileCreatesPrivateResult(t *testing.T) {
	filename, err := newRequestFile()
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(filepath.Dir(filename))
	info, err := os.Stat(filepath.Dir(filename))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatalf("expected private directory 0700, got %o", info.Mode().Perm())
	}
	if err := writeCommandResult(filename, "/tmp/config"); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "KUBECONFIGTOUSE:/tmp/config" {
		t.Fatalf("unexpected result %q", content)
	}
}
