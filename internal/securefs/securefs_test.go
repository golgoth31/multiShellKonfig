package securefs

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, filename, content string) {
	t.Helper()
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func requireMode(t *testing.T, filename string, want fs.FileMode) {
	t.Helper()
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != want {
		t.Fatalf("%s: expected mode %o, got %o", filename, want, got)
	}
}

func TestReadFileWithin(t *testing.T) {
	parent := t.TempDir()
	base := filepath.Join(parent, "base")
	outside := filepath.Join(parent, "outside")
	for _, dir := range []string{filepath.Join(base, "certs"), outside} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	key := filepath.Join(base, "certs", "key")
	secret := filepath.Join(outside, "secret")
	writeFile(t, key, "key")
	writeFile(t, secret, "secret")
	symlink(t, filepath.Join("certs", "key"), filepath.Join(base, "inside-link"))
	symlink(t, key, filepath.Join(base, "inside-absolute-link"))
	symlink(t, secret, filepath.Join(base, "outside-link"))
	symlink(t, outside, filepath.Join(base, "outside-dir"))
	baseLink := filepath.Join(parent, "base-link")
	symlink(t, base, baseLink)

	tests := []struct {
		name, base, target string
		wantErr            error
	}{
		{name: "relative", base: base, target: "certs/key"},
		{name: "parent component staying inside", base: base, target: "certs/../certs/key"},
		{name: "absolute inside", base: base, target: key},
		{name: "link staying inside", base: base, target: "inside-link"},
		{name: "absolute link staying inside", base: base, target: "inside-absolute-link"},
		{name: "symlinked base", base: baseLink, target: "certs/key"},
		{name: "absolute through symlinked base", base: baseLink, target: filepath.Join(baseLink, "certs", "key")},
		{name: "traversal", base: base, target: "../outside/secret", wantErr: ErrOutsideBase},
		{name: "absolute outside", base: base, target: secret, wantErr: ErrOutsideBase},
		{name: "link outside", base: base, target: "outside-link", wantErr: ErrOutsideBase},
		{name: "directory link outside", base: base, target: "outside-dir/secret", wantErr: ErrOutsideBase},
		{name: "missing", base: base, target: "missing", wantErr: fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := ReadFileWithin(tt.base, tt.target)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("expected error %v, got %v", tt.wantErr, err)
			}
			if tt.wantErr == nil && string(data) != "key" {
				t.Fatalf("unexpected content %q", data)
			}
			if tt.wantErr != nil && data != nil {
				t.Fatalf("content returned with an error: %q", data)
			}
		})
	}
	if _, err := ReadFileWithin(base, ""); err == nil {
		t.Fatal("expected empty path rejection")
	}
}

func TestReadFileWithinSymlinkRace(t *testing.T) {
	base := t.TempDir()
	secret := filepath.Join(t.TempDir(), "secret")
	writeFile(t, secret, "secret")
	target := filepath.Join(base, "target")
	regular := filepath.Join(base, "regular")
	link := filepath.Join(base, "link")

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.WriteFile(regular, []byte("key"), 0600)
			_ = os.Rename(regular, target)
			_ = os.Symlink(secret, link)
			_ = os.Rename(link, target)
		}
	}()
	defer func() {
		close(stop)
		<-done
	}()
	for range 5000 {
		data, err := ReadFileWithin(base, "target")
		if err == nil && string(data) == "secret" {
			t.Fatal("read escaped through a symlink race")
		}
	}
}

func TestEnsureDir(t *testing.T) {
	parent := t.TempDir()
	base := filepath.Join(parent, "base")
	if err := os.Mkdir(base, 0755); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(base, "a/b"); err != nil {
		t.Fatal(err)
	}
	requireMode(t, filepath.Join(base, "a", "b"), 0700)
	requireMode(t, base, 0755)

	baseLink := filepath.Join(parent, "link")
	symlink(t, base, baseLink)
	if err := EnsureDir(baseLink, "."); err != nil {
		t.Fatalf("symlinked base rejected: %v", err)
	}
	requireMode(t, base, 0700)

	outside := t.TempDir()
	symlink(t, outside, filepath.Join(base, "linked"))
	if err := EnsureDir(base, "linked"); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink, got %v", err)
	}
	if err := EnsureDir(base, "../outside"); !errors.Is(err, ErrOutsideBase) {
		t.Fatalf("expected ErrOutsideBase, got %v", err)
	}
}

func TestWriteFileAtomicKeepsParentMode(t *testing.T) {
	base := t.TempDir()
	if err := os.Chmod(base, 0755); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(base, "new/file", []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	requireMode(t, base, 0755)
	requireMode(t, filepath.Join(base, "new"), 0700)
	requireMode(t, filepath.Join(base, "new", "file"), 0600)
}

func TestWriteFileAtomicReplacesInsteadOfTruncating(t *testing.T) {
	base := t.TempDir()
	filename := filepath.Join(base, "config")
	writeFile(t, filename, "old")
	old, err := os.Open(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := WriteFileAtomic(base, "config", []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(old)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "old" {
		t.Fatalf("file was modified in place: %q", content)
	}
}

func TestWriteNewFileRefusesExistingFile(t *testing.T) {
	base := t.TempDir()
	writeFile(t, filepath.Join(base, "taken"), "keep")
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := writeNewFile(root, "taken", []byte("bad"), 0600); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("expected ErrExist, got %v", err)
	}
}

func TestWriteFileAtomicRejectsDirectoryAndLeavesNoTempFile(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(base, "dir", []byte("bad"), 0600); err == nil {
		t.Fatal("expected directory destination rejection")
	}
	if err := WriteFileAtomic(base, "file", []byte("good"), 0600); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("unexpected leftover files: %v", entries)
	}
}

func TestWriteFileAtomicReplacesPermissionsAndRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(filename, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(dir, "config.yaml", []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected 0600, got %o", info.Mode().Perm())
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(dir, "link", []byte("bad"), 0600); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink, got %v", err)
	}
	content, err := os.ReadFile(outside)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "keep" {
		t.Fatalf("symlink target changed: %q", content)
	}
}

func TestWriteFileAtomicRejectsParentComponent(t *testing.T) {
	base := t.TempDir()
	if err := WriteFileAtomic(base, "safe/../../outside", []byte("bad"), 0600); !errors.Is(err, ErrOutsideBase) {
		t.Fatalf("expected ErrOutsideBase, got %v", err)
	}
}

func TestWriteFileAtomicParentSymlinkRace(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "linked")
	for i := 0; i < 1000; i++ {
		if err := os.RemoveAll(link); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(link, 0700); err != nil {
			t.Fatal(err)
		}
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = os.RemoveAll(link)
				_ = os.Symlink(outside, link)
				_ = os.Remove(link)
				_ = os.Mkdir(link, 0700)
			}
		}()
		_ = WriteFileAtomic(root, "linked/config", []byte("data"), 0600)
		close(stop)
		<-done
		if _, err := os.Stat(filepath.Join(outside, "config")); err == nil {
			t.Fatal("write escaped through a parent symlink race")
		}
		_ = os.Remove(filepath.Join(outside, "config"))
	}
}

func TestWriteFileAtomicRejectsSymlinkParent(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "linked")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(root, "linked/config.yaml", []byte("bad"), 0600); !errors.Is(err, ErrSymlink) {
		t.Fatalf("expected ErrSymlink, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(outside, "config.yaml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("file created through symlink parent: %v", err)
	}
}
