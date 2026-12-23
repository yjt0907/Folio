package fs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var (
	ErrInvalidName    = errors.New("名称包含非法字符或为空")
	ErrAlreadyExists  = errors.New("目标名称已存在")
	ErrMoveIntoSelf   = errors.New("不能将文件夹移动到自身或子目录中")
	ErrSameLocation   = errors.New("源路径与目标路径相同")
)

const invalidWindowsChars = `<>:"/\|?*`

// ValidateName ensures a single path segment is safe on the current filesystem.
func ValidateName(name string) error {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || trimmed == "." || trimmed == ".." {
		return ErrInvalidName
	}
	if strings.ContainsRune(trimmed, 0) || strings.ContainsRune(trimmed, '/') {
		return ErrInvalidName
	}
	if runtime.GOOS == "windows" {
		if strings.ContainsAny(trimmed, invalidWindowsChars) {
			return ErrInvalidName
		}
		if strings.HasSuffix(trimmed, ".") || strings.HasSuffix(trimmed, " ") {
			return ErrInvalidName
		}
	}
	return nil
}

// CreateDir creates a new subdirectory under parent.
func CreateDir(parent, name string) (string, error) {
	if err := ValidateName(name); err != nil {
		return "", err
	}
	target := filepath.Join(filepath.Clean(parent), strings.TrimSpace(name))
	if _, err := os.Lstat(target); err == nil {
		return "", ErrAlreadyExists
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		return "", err
	}
	return target, nil
}

// Rename renames a file, directory, or .lnk shortcut within its parent directory.
// Renaming a .lnk only renames the shortcut file itself.
func Rename(srcPath, newName string) (string, error) {
	if err := ValidateName(newName); err != nil {
		return "", err
	}
	cleanSrc := filepath.Clean(srcPath)
	dst := filepath.Join(filepath.Dir(cleanSrc), strings.TrimSpace(newName))
	if cleanSrc == dst {
		return "", ErrSameLocation
	}
	srcInfo, err := os.Lstat(cleanSrc)
	if err != nil {
		return "", err
	}
	// Allow case-only rename on case-insensitive filesystems (Windows, default macOS APFS).
	if dstInfo, err := os.Lstat(dst); err == nil {
		if !os.SameFile(srcInfo, dstInfo) {
			return "", ErrAlreadyExists
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.Rename(cleanSrc, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// Move relocates a file, directory, or .lnk shortcut into dstDir.
// Moving a .lnk only moves the shortcut file itself.
// Falls back to copy-then-remove across devices/volumes only after full copy succeeds.
func Move(srcPath, dstDir string) (string, error) {
	cleanSrc, err := filepath.Abs(filepath.Clean(srcPath))
	if err != nil {
		return "", err
	}
	cleanDstDir, err := filepath.Abs(filepath.Clean(dstDir))
	if err != nil {
		return "", err
	}

	info, err := os.Stat(cleanDstDir)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("目标不是文件夹: %s", cleanDstDir)
	}

	// Prevent moving a directory into itself or its own descendants.
	srcInfo, err := os.Lstat(cleanSrc)
	if err != nil {
		return "", err
	}
	if srcInfo.IsDir() {
		if isSameOrDescendant(cleanSrc, cleanDstDir) {
			return "", ErrMoveIntoSelf
		}
	}

	dst := filepath.Join(cleanDstDir, filepath.Base(cleanSrc))
	if cleanSrc == dst || ((runtime.GOOS == "windows" || runtime.GOOS == "darwin") && strings.EqualFold(cleanSrc, dst)) {
		return "", ErrSameLocation
	}
	if _, err := os.Lstat(dst); err == nil {
		return "", ErrAlreadyExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := moveWithCrossDeviceFallback(cleanSrc, dst); err != nil {
		return "", err
	}
	return dst, nil
}

func isSameOrDescendant(srcDir, dstDir string) bool {
	s, d := srcDir, dstDir
	if rs, err := filepath.EvalSymlinks(s); err == nil {
		s = rs
	}
	if rd, err := filepath.EvalSymlinks(d); err == nil {
		d = rd
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		s = strings.ToLower(s)
		d = strings.ToLower(d)
	}
	rel, err := filepath.Rel(s, d)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func moveWithCrossDeviceFallback(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if !isCrossDeviceErr(err) {
		return err
	}

	// Cross-device fallback: copy completely before removing source.
	if err := copyEntryRecursive(src, dst); err != nil {
		_ = removeAllWritable(dst)
		return err
	}
	return removeAllWritable(src)
}

func copyEntryRecursive(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		target, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(target, dst)
	}
	if mode.IsDir() {
		// Create with owner rwx so read-only directories (e.g. 0555) can be populated first.
		if err := os.Mkdir(dst, mode.Perm()|0o700); err != nil {
			return err
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if err := copyEntryRecursive(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return os.Chmod(dst, mode.Perm())
	}
	if !mode.IsRegular() {
		return fmt.Errorf("不支持跨设备移动特殊文件: %s", src)
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm()|0o200)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode.Perm())
}

func removeAllWritable(path string) error {
	err := os.RemoveAll(path)
	if err == nil {
		return nil
	}
	// Restore owner write/execute permissions on read-only dirs and retry once.
	_ = filepath.WalkDir(path, func(p string, d os.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			_ = os.Chmod(p, 0o700)
		} else {
			_ = os.Chmod(p, 0o600)
		}
		return nil
	})
	return os.RemoveAll(path)
}
