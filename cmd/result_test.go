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

func TestWriteCommandResultGuards(t *testing.T) {
	tests := []struct {
		name, dir string
		prepare   func(t *testing.T, dir string)
	}{
		{name: "wrong prefix", dir: "other-1", prepare: func(t *testing.T, dir string) {
			mustMkdir(t, dir, 0700)
			mustWriteFile(t, filepath.Join(dir, "result"))
		}},
		{name: "shared directory", dir: "msk-1", prepare: func(t *testing.T, dir string) {
			mustMkdir(t, dir, 0755)
			mustWriteFile(t, filepath.Join(dir, "result"))
		}},
		{name: "symlinked directory", dir: "msk-1", prepare: func(t *testing.T, dir string) {
			target := t.TempDir()
			if err := os.Chmod(target, 0700); err != nil {
				t.Fatal(err)
			}
			mustWriteFile(t, filepath.Join(target, "result"))
			mustSymlink(t, target, dir)
		}},
		{name: "symlinked file", dir: "msk-1", prepare: func(t *testing.T, dir string) {
			target := filepath.Join(t.TempDir(), "target")
			mustWriteFile(t, target)
			mustMkdir(t, dir, 0700)
			mustSymlink(t, target, filepath.Join(dir, "result"))
		}},
		{name: "directory instead of file", dir: "msk-1", prepare: func(t *testing.T, dir string) {
			mustMkdir(t, dir, 0700)
			mustMkdir(t, filepath.Join(dir, "result"), 0700)
		}},
		{name: "missing file", dir: "msk-1", prepare: func(t *testing.T, dir string) {
			mustMkdir(t, dir, 0700)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Setenv("TMPDIR", tempDir)
			dir := filepath.Join(tempDir, tt.dir)
			tt.prepare(t, dir)
			if err := writeCommandResult(filepath.Join(dir, "result"), "/tmp/config"); err == nil {
				t.Fatal("expected request path rejection")
			}
		})
	}
}

func mustMkdir(t *testing.T, dir string, mode fs.FileMode) {
	t.Helper()
	if err := os.Mkdir(dir, mode); err != nil {
		t.Fatal(err)
	}
}

func mustWriteFile(t *testing.T, filename string) {
	t.Helper()
	if err := os.WriteFile(filename, nil, 0600); err != nil {
		t.Fatal(err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}
