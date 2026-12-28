// Package securefs provides confined path resolution and atomic file operations.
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

// ErrOutsideBase indicates that a path or one of its components is unsafe.
var ErrOutsideBase = errors.New("path escapes base directory")

func hasParentComponent(name string) bool {
	for _, component := range strings.Split(filepath.ToSlash(name), "/") {
		if component == ".." {
			return true
		}
	}
	return false
}

// ResolveExistingWithin resolves target and ensures it remains below baseDir.
func ResolveExistingWithin(baseDir, target string) (string, error) {
	if filepath.IsAbs(target) || hasParentComponent(target) {
		return "", ErrOutsideBase
	}
	base, err := filepath.EvalSymlinks(baseDir)
	if err != nil {
		return "", err
	}
	target = filepath.Join(base, target)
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
	if name == "" || name == "." || filepath.IsAbs(name) || hasParentComponent(name) {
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
func EnsureDir(dir string) error {
	root, rel, err := openWriteRoot(filepath.Join(dir, ".keep"))
	if err != nil {
		return err
	}
	defer root.Close()
	dirRel := path.Dir(rel)
	if dirRel != "." {
		if err := root.MkdirAll(dirRel, 0700); err != nil {
			return err
		}
	}
	if err := rejectSymlinkInRoot(root, dirRel); err != nil {
		return err
	}
	return root.Chmod(dirRel, 0700)
}

// WriteFileAtomic writes data through a temporary file and atomically renames it.
func WriteFileAtomic(filename string, data []byte, perm fs.FileMode) error {
	root, rel, err := openWriteRoot(filename)
	if err != nil {
		return err
	}
	defer root.Close()
	dir := path.Dir(rel)
	if dir != "." {
		if err := root.MkdirAll(dir, 0700); err != nil {
			return err
		}
	}
	if err := root.Chmod(dir, 0700); err != nil {
		return err
	}
	if err := rejectSymlinkInRoot(root, rel); err != nil {
		return err
	}
	if info, err := root.Lstat(rel); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("destination is not a regular file: %s", filename)
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if perm == 0 {
		perm = 0600
	}
	tempName, err := newTempName(dir)
	if err != nil {
		return err
	}
	defer root.Remove(tempName)
	file, err := root.OpenFile(tempName, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if err := file.Chmod(perm); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := rejectSymlinkInRoot(root, rel); err != nil {
		return err
	}
	return root.Rename(tempName, rel)
}

// ReadFileWithin reads a relative file without following a link outside baseDir.
func ReadFileWithin(baseDir, target string) ([]byte, error) {
	if target == "" || filepath.IsAbs(target) || hasParentComponent(target) {
		return nil, ErrOutsideBase
	}
	root, rel, err := openWriteRoot(filepath.Join(baseDir, ".placeholder"))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	baseRel := path.Dir(rel)
	readRoot := root
	if baseRel != "." {
		readRoot, err = root.OpenRoot(baseRel)
		if err != nil {
			return nil, err
		}
		defer readRoot.Close()
	}
	target = filepath.ToSlash(filepath.Clean(target))
	if err := rejectSymlinkInRoot(readRoot, target); err != nil {
		return nil, err
	}
	return readRoot.ReadFile(target)
}

// openWriteRoot opens the nearest existing parent directory and returns a path
// relative to that directory. Root handles keep later operations confined even
// if a descendant is replaced by a symlink.
func openWriteRoot(filename string) (*os.Root, string, error) {
	if filename == "" || hasParentComponent(filename) {
		return nil, "", ErrOutsideBase
	}
	absolute, err := filepath.Abs(filename)
	if err != nil {
		return nil, "", err
	}
	anchor := filepath.Dir(absolute)
	for {
		info, err := os.Lstat(anchor)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return nil, "", ErrOutsideBase
			}
			if !info.IsDir() {
				return nil, "", fmt.Errorf("not a directory: %s", anchor)
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, "", err
		}
		parent := filepath.Dir(anchor)
		if parent == anchor {
			return nil, "", ErrOutsideBase
		}
		anchor = parent
	}
	if err := rejectSymlinkPath(anchor); err != nil {
		return nil, "", err
	}
	rel, err := filepath.Rel(anchor, absolute)
	if err != nil {
		return nil, "", err
	}
	parent := filepath.Dir(anchor)
	if parent == anchor {
		root, err := os.OpenRoot(anchor)
		return root, filepath.ToSlash(rel), err
	}
	parentRoot, err := os.OpenRoot(parent)
	if err != nil {
		return nil, "", err
	}
	defer parentRoot.Close()
	root, err := parentRoot.OpenRoot(filepath.Base(anchor))
	if err != nil {
		return nil, "", err
	}
	return root, filepath.ToSlash(rel), nil
}

func newTempName(dir string) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	return path.Join(dir, ".msk-"+hex.EncodeToString(random[:])), nil
}

// rejectSymlinkPath rejects a symlink below a safe root. System aliases such as
// /var on macOS are resolved before inspecting the path components.
func rejectSymlinkPath(filePath string) error {
	absolute, err := filepath.Abs(filePath)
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
		root, err = filepath.Abs(root)
		if err != nil {
			continue
		}
		root = filepath.Clean(root)
		rel, err := filepath.Rel(root, absolute)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		resolvedRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			continue
		}
		handle, err := os.OpenRoot(resolvedRoot)
		if err != nil {
			return err
		}
		defer handle.Close()
		return rejectSymlinkInRoot(handle, filepath.ToSlash(rel))
	}
	return rejectSymlinkFromFilesystemRoot(absolute)
}

func rejectSymlinkInRoot(root *os.Root, rel string) error {
	if rel == "." {
		return nil
	}
	current := ""
	for _, component := range strings.Split(rel, "/") {
		if component == "" || component == "." {
			continue
		}
		if component == ".." {
			return ErrOutsideBase
		}
		current = path.Join(current, component)
		info, err := root.Lstat(current)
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

func rejectSymlinkFromFilesystemRoot(filePath string) error {
	volume := filepath.VolumeName(filePath)
	current := volume + string(filepath.Separator)
	rel := strings.TrimPrefix(filePath, current)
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
