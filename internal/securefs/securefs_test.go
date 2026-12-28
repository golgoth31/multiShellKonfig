package securefs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveExistingWithin(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "certs"), 0700); err != nil {
		t.Fatal(err)
	}
	key := filepath.Join(base, "certs", "client.key")
	if err := os.WriteFile(key, []byte("key"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveExistingWithin(base, "certs/client.key"); err != nil {
		t.Fatalf("valid path rejected: %v", err)
	}
	for _, target := range []string{"../outside", "/etc/passwd", "certs/../certs/client.key"} {
		if _, err := ResolveExistingWithin(base, target); !errors.Is(err, ErrOutsideBase) {
			t.Errorf("target %q: expected ErrOutsideBase, got %v", target, err)
		}
	}
}

func TestSecureJoinRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"../outside", "/absolute", "a/../../outside", "certs/../client.key"} {
		if _, err := SecureJoin(base, name); !errors.Is(err, ErrOutsideBase) {
			t.Errorf("name %q: expected ErrOutsideBase, got %v", name, err)
		}
	}
	if _, err := SecureJoin(base, "id/hash/default.yaml"); err != nil {
		t.Fatalf("valid relative path rejected: %v", err)
	}
}

func TestWriteFileAtomicReplacesPermissionsAndRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	filename := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(filename, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(filename, []byte("new"), 0600); err != nil {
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
	if err := WriteFileAtomic(link, []byte("bad"), 0600); err == nil {
		t.Fatal("expected symlink rejection")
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
	filename := filepath.Join(base, "safe") + "/../outside"
	if err := WriteFileAtomic(filename, []byte("bad"), 0600); !errors.Is(err, ErrOutsideBase) {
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
		_ = WriteFileAtomic(filepath.Join(link, "config"), []byte("data"), 0600)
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
	filename := filepath.Join(link, "config.yaml")
	if err := WriteFileAtomic(filename, []byte("bad"), 0600); err == nil {
		t.Fatal("expected symlink parent rejection")
	}
	if _, err := os.Stat(filepath.Join(outside, "config.yaml")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("file created through symlink parent: %v", err)
	}
}
