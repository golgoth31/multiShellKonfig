// Package securefs provides confined reads and atomic writes.
//
// Every function takes a trusted base directory and a name below it. The base
// is chosen by the user or by msk, so symlinks leading to it are followed (for
// example a ~/.kube managed by a dotfiles tool, or /tmp on macOS). The name is
// not trusted and can never lead outside the base.
package securefs

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const privateDirPerm = 0700

var (
	// ErrOutsideBase indicates that a path leads outside its base directory.
	ErrOutsideBase = errors.New("path escapes base directory")
	// ErrSymlink indicates that a write would go through a symbolic link.
	ErrSymlink = errors.New("symbolic links are not allowed here")
)

// EnsureDir creates baseDir/name if needed and forces its mode to 0700, even if
// it already existed. Use it only for directories owned by msk. A name of "."
// designates baseDir itself. Symlinks below baseDir are rejected.
func EnsureDir(baseDir, name string) error {
	if !filepath.IsLocal(name) {
		return fmt.Errorf("%s: %w", name, ErrOutsideBase)
	}
	if err := os.MkdirAll(baseDir, privateDirPerm); err != nil {
		return err
	}
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return err
	}
	defer root.Close()

	rel := filepath.ToSlash(filepath.Clean(name))
	if err := rejectSymlinks(root, rel); err != nil {
		return err
	}
	if err := root.MkdirAll(rel, privateDirPerm); err != nil {
		return err
	}
	return root.Chmod(rel, privateDirPerm)
}

// WriteFileAtomic writes data to a temporary file next to baseDir/name, then
// renames it over the destination. baseDir must exist. Missing directories
// below it are created with mode 0700; the mode of existing ones is unchanged.
// Symlinks below baseDir and non-regular destinations are rejected.
func WriteFileAtomic(baseDir, name string, data []byte, perm fs.FileMode) error {
	if !filepath.IsLocal(name) {
		return fmt.Errorf("%s: %w", name, ErrOutsideBase)
	}
	root, err := os.OpenRoot(baseDir)
	if err != nil {
		return err
	}
	defer root.Close()

	rel := filepath.ToSlash(filepath.Clean(name))
	if err := rejectSymlinks(root, rel); err != nil {
		return err
	}
	dir := path.Dir(rel)
	if err := root.MkdirAll(dir, privateDirPerm); err != nil {
		return err
	}
	info, err := root.Lstat(rel)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("destination is not a regular file: %s", filepath.Join(baseDir, name))
	}

	tempName, err := newTempName(dir)
	if err != nil {
		return err
	}
	// After a successful rename this is a no-op.
	defer root.Remove(tempName)
	if err := writeNewFile(root, tempName, data, perm); err != nil {
		return err
	}
	return root.Rename(tempName, rel)
}

// ReadFileWithin reads target, which is absolute or relative to baseDir. The
// file must be inside baseDir once every symlink is resolved, so links that
// stay inside are followed and links that leave return ErrOutsideBase.
func ReadFileWithin(baseDir, target string) ([]byte, error) {
	if target == "" {
		return nil, errors.New("empty file path")
	}
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, err
	}
	if base, err = filepath.EvalSymlinks(base); err != nil {
		return nil, err
	}
	candidate := target
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(base, candidate)
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(base, resolved)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(rel) {
		return nil, fmt.Errorf("%s: %w", target, ErrOutsideBase)
	}
	// The root handle keeps the read confined if a component is replaced by a
	// symlink after the check above.
	root, err := os.OpenRoot(base)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.ReadFile(rel)
}

func writeNewFile(root *os.Root, name string, data []byte, perm fs.FileMode) error {
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	// The umask may have removed bits from perm.
	err = file.Chmod(perm)
	if err == nil {
		_, err = file.Write(data)
	}
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

func newTempName(dir string) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return path.Join(dir, ".msk-"+hex.EncodeToString(random[:])), nil
}

// rejectSymlinks returns ErrSymlink if a component of rel is a symlink.
// Components that do not exist yet are accepted.
func rejectSymlinks(root *os.Root, rel string) error {
	current := ""
	for _, component := range strings.Split(rel, "/") {
		current = path.Join(current, component)
		info, err := root.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: %w", filepath.Join(root.Name(), current), ErrSymlink)
		}
	}
	return nil
}
