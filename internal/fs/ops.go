package fs

import (
	"errors"
	"fmt"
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
	// Allow case-only rename on Windows; otherwise block overwriting existing entries.
	sameInsensitive := runtime.GOOS == "windows" && strings.EqualFold(cleanSrc, dst)
	if !sameInsensitive {
		if _, err := os.Lstat(dst); err == nil {
			return "", ErrAlreadyExists
		}
	}
	if err := os.Rename(cleanSrc, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// Move relocates a file, directory, or .lnk shortcut into dstDir.
// Moving a .lnk only moves the shortcut file itself.
func Move(srcPath, dstDir string) (string, error) {
	cleanSrc := filepath.Clean(srcPath)
	cleanDstDir := filepath.Clean(dstDir)

	info, err := os.Lstat(cleanDstDir)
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
		rel, err := filepath.Rel(cleanSrc, cleanDstDir)
		if err == nil && (rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))) {
			return "", ErrMoveIntoSelf
		}
	}

	dst := filepath.Join(cleanDstDir, filepath.Base(cleanSrc))
	if cleanSrc == dst || (runtime.GOOS == "windows" && strings.EqualFold(cleanSrc, dst)) {
		return "", ErrSameLocation
	}
	if _, err := os.Lstat(dst); err == nil {
		return "", ErrAlreadyExists
	}
	if err := os.Rename(cleanSrc, dst); err != nil {
		return "", err
	}
	return dst, nil
}
