// Package securefs provides confined path resolution and atomic file writes.
package securefs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrOutsideBase indicates that a path or one of its components is unsafe.
var ErrOutsideBase = errors.New("path escapes base directory")

// ResolveExistingWithin resolves target and ensures it remains below baseDir.
func ResolveExistingWithin(baseDir, target string) (string, error) {
	base, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(base, target)
	}
	target = filepath.Clean(target)
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrOutsideBase
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		return "", err
	}
	rel, err = filepath.Rel(base, resolved)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrOutsideBase
	}
	return resolved, nil
}

// SecureJoin joins a relative name to baseDir without allowing traversal or symlinks.
func SecureJoin(baseDir, name string) (string, error) {
	if name == "" || name == "." || filepath.IsAbs(name) {
		return "", ErrOutsideBase
	}
	base, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	candidate := filepath.Join(base, name)
	rel, err := filepath.Rel(base, candidate)
	if err != nil {
		return "", err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrOutsideBase
	}
	if err := rejectSymlinkPath(base); err != nil {
		return "", err
	}
	if err := rejectSymlinkPath(candidate); err != nil {
		return "", err
	}
	return candidate, nil
}

// EnsureDir creates a managed directory and enforces private permissions.
func EnsureDir(path string) error {
	if err := rejectSymlinkPath(path); err != nil {
		return err
	}
	if err := os.MkdirAll(path, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("not a safe directory: %s", path)
	}
	return os.Chmod(path, 0700)
}

// WriteFileAtomic writes data through a temporary file and atomically renames it.
func WriteFileAtomic(filename string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(filename)
	if err := EnsureDir(dir); err != nil {
		return err
	}
	if err := rejectSymlinkPath(filename); err != nil {
		return err
	}
	if info, err := os.Lstat(filename); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("destination is not a regular file: %s", filename)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if perm == 0 {
		perm = 0600
	}
	tmp, err := os.CreateTemp(dir, ".msk-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := rejectSymlinkPath(filename); err != nil {
		return err
	}
	return os.Rename(tmpName, filename)
}

// rejectSymlinkPath rejects a symlink below a safe root. System aliases such as
// /var on macOS are resolved before inspecting the path components.
func rejectSymlinkPath(path string) error {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	absolute = filepath.Clean(absolute)
	roots := make([]string, 0, 2)
	if tempDir := os.TempDir(); tempDir != "" {
		roots = append(roots, tempDir)
	}
	if homeDir, err := os.UserHomeDir(); err == nil && homeDir != "" {
		roots = append(roots, homeDir)
	}
	for _, root := range roots {
		root = filepath.Clean(root)
		rel, err := filepath.Rel(root, absolute)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		resolvedRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		return rejectSymlinkBelowRoot(resolvedRoot, rel)
	}
	return rejectSymlinkFromFilesystemRoot(absolute)
}

func rejectSymlinkBelowRoot(root, rel string) error {
	current := root
	if rel == "." {
		return nil
	}
	for _, component := range strings.Split(rel, string(filepath.Separator)) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrOutsideBase
		}
	}
	return nil
}

func rejectSymlinkFromFilesystemRoot(path string) error {
	volume := filepath.VolumeName(path)
	current := volume + string(filepath.Separator)
	rel := strings.TrimPrefix(path, current)
	for _, component := range strings.Split(rel, string(filepath.Separator)) {
		if component == "" {
			continue
		}
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrOutsideBase
		}
	}
	return nil
}
