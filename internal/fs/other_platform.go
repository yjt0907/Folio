//go:build !windows

package fs

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

// GetFileID returns a stable device:inode identifier on Unix filesystems so notes
// survive rename and move operations within the same volume.
func GetFileID(path string) string {
	info, err := os.Lstat(filepath.Clean(path))
	if err != nil {
		return ""
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return ""
	}
	return fmt.Sprintf("%x:%x", uint64(st.Dev), uint64(st.Ino))
}

// IsHidden follows POSIX dotfile conventions.
func IsHidden(_ string, name string) bool {
	return strings.HasPrefix(name, ".")
}

// MoveToTrash moves a file or directory to the user's trash directory instead of
// permanently deleting it. On Linux/BSD it follows the FreeDesktop XDG Trash spec;
// on macOS it uses ~/.Trash.
func MoveToTrash(path string) error {
	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}

	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return fmt.Errorf("无法确定用户主目录: %w", err)
		}
		trashDir := filepath.Join(home, ".Trash")
		if err := os.MkdirAll(trashDir, 0o700); err != nil {
			return fmt.Errorf("无法创建废纸篓目录: %w", err)
		}
		name, err := uniqueTrashName(trashDir, "", filepath.Base(abs))
		if err != nil {
			return err
		}
		return moveEntryToTrash(abs, filepath.Join(trashDir, name))
	}

	trashRoot, err := xdgTrashDir()
	if err != nil {
		return err
	}
	filesDir := filepath.Join(trashRoot, "files")
	infoDir := filepath.Join(trashRoot, "info")
	if err := os.MkdirAll(filesDir, 0o700); err != nil {
		return fmt.Errorf("无法创建回收站目录: %w", err)
	}
	if err := os.MkdirAll(infoDir, 0o700); err != nil {
		return fmt.Errorf("无法创建回收站元数据目录: %w", err)
	}

	name, infoFile, err := reserveTrashInfo(filesDir, infoDir, abs)
	if err != nil {
		return err
	}
	dst := filepath.Join(filesDir, name)
	if err := moveEntryToTrash(abs, dst); err != nil {
		_ = os.Remove(infoFile)
		return fmt.Errorf("移入回收站失败: %w", err)
	}
	return nil
}

func xdgTrashDir() (string, error) {
	if xdg := os.Getenv("XDG_DATA_HOME"); xdg != "" && filepath.IsAbs(xdg) {
		return filepath.Join(xdg, "Trash"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("无法确定用户主目录: %w", err)
	}
	return filepath.Join(home, ".local", "share", "Trash"), nil
}

func reserveTrashInfo(filesDir, infoDir, absPath string) (string, string, error) {
	base := filepath.Base(absPath)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	timestamp := time.Now().Format("2006-01-02T15:04:05")
	meta := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", encodeTrashPath(absPath), timestamp)

	for i := 0; i < 10000; i++ {
		candidate := base
		if i > 0 {
			candidate = fmt.Sprintf("%s.%d%s", stem, i, ext)
		}
		if _, err := os.Lstat(filepath.Join(filesDir, candidate)); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", "", err
		}

		infoPath := filepath.Join(infoDir, candidate+".trashinfo")
		f, err := os.OpenFile(infoPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				continue
			}
			return "", "", err
		}
		if _, werr := f.WriteString(meta); werr != nil {
			_ = f.Close()
			_ = os.Remove(infoPath)
			return "", "", werr
		}
		if cerr := f.Close(); cerr != nil {
			_ = os.Remove(infoPath)
			return "", "", cerr
		}
		return candidate, infoPath, nil
	}
	return "", "", fmt.Errorf("无法为 %s 生成唯一的回收站名称", base)
}

func uniqueTrashName(filesDir, infoDir, base string) (string, error) {
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 0; i < 10000; i++ {
		candidate := base
		if i > 0 {
			candidate = fmt.Sprintf("%s.%d%s", stem, i, ext)
		}
		if _, err := os.Lstat(filepath.Join(filesDir, candidate)); err == nil {
			continue
		}
		if infoDir != "" {
			if _, err := os.Lstat(filepath.Join(infoDir, candidate+".trashinfo")); err == nil {
				continue
			}
		}
		return candidate, nil
	}
	return "", fmt.Errorf("无法为 %s 生成唯一的回收站名称", base)
}

func encodeTrashPath(absPath string) string {
	parts := strings.Split(absPath, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func moveEntryToTrash(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if !errors.Is(err, syscall.EXDEV) {
		return err
	}

	// Cross-device fallback: copy completely into trash before removing source.
	if err := copyEntryRecursive(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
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
		if err := os.Mkdir(dst, mode.Perm()); err != nil {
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
		return nil
	}
	if !mode.IsRegular() {
		return fmt.Errorf("不支持跨设备移动特殊文件: %s", src)
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode.Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// OpenDefault opens a file or directory using the platform's default handler.
func OpenDefault(path string) error {
	clean := filepath.Clean(path)
	opener := "xdg-open"
	if runtime.GOOS == "darwin" {
		opener = "open"
	}
	bin, err := exec.LookPath(opener)
	if err != nil {
		return fmt.Errorf("未找到 %s，无法使用默认程序打开", opener)
	}
	return exec.Command(bin, clean).Start()
}

// CopyToClipboard writes text via native clipboard tools when available locally,
// falling back to OSC 52 for SSH or headless terminals.
func CopyToClipboard(text string) error {
	inSSH := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != ""
	if !inSSH {
		if err := copyWithSystemTool(text); err == nil {
			return nil
		}
	}
	if err := copyWithOSC52(text); err == nil {
		return nil
	}
	return fmt.Errorf("未找到可用的剪贴板工具（如 wl-copy / xclip / xsel / pbcopy）")
}

func copyWithSystemTool(text string) error {
	type clipCmd struct {
		name string
		args []string
	}
	var candidates []clipCmd
	if runtime.GOOS == "darwin" {
		candidates = []clipCmd{{name: "pbcopy"}}
	} else {
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			candidates = append(candidates, clipCmd{name: "wl-copy"})
		}
		candidates = append(candidates,
			clipCmd{name: "xclip", args: []string{"-selection", "clipboard"}},
			clipCmd{name: "xsel", args: []string{"--clipboard", "--input"}},
		)
	}
	for _, c := range candidates {
		bin, err := exec.LookPath(c.name)
		if err != nil {
			continue
		}
		cmd := exec.Command(bin, c.args...)
		cmd.Stdin = strings.NewReader(text)
		if err := cmd.Run(); err == nil {
			return nil
		}
	}
	return errors.New("no system clipboard tool available")
}

func copyWithOSC52(text string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(text))
	if len(encoded) > 100000 {
		return errors.New("clipboard payload exceeds OSC 52 limit")
	}
	seq := fmt.Sprintf("\x1b]52;c;%s\x07", encoded)

	tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err == nil {
		defer tty.Close()
		_, err = tty.WriteString(seq)
		return err
	}
	_, err = os.Stderr.WriteString(seq)
	return err
}

// ListDrives returns "/" plus common mounted subdirectories on Unix systems.
func ListDrives() []string {
	seen := map[string]bool{"/": true}
	drives := []string{"/"}

	var roots []string
	if runtime.GOOS == "darwin" {
		roots = []string{"/Volumes"}
	} else {
		roots = []string{"/mnt", "/media"}
		if user := os.Getenv("USER"); user != "" {
			roots = append(roots, filepath.Join("/media", user), filepath.Join("/run/media", user))
		}
	}

	var extras []string
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			full := filepath.Join(root, e.Name())
			if seen[full] {
				continue
			}
			seen[full] = true
			extras = append(extras, full)
		}
	}
	sort.Strings(extras)
	return append(drives, extras...)
}
