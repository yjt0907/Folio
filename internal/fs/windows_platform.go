//go:build windows

package fs

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/term"
)

var (
	modShell32          = windows.NewLazySystemDLL("shell32.dll")
	procSHFileOperation = modShell32.NewProc("SHFileOperationW")
	procShellExecute    = modShell32.NewProc("ShellExecuteW")

	modUser32            = windows.NewLazySystemDLL("user32.dll")
	procOpenClipboard    = modUser32.NewProc("OpenClipboard")
	procCloseClipboard   = modUser32.NewProc("CloseClipboard")
	procEmptyClipboard   = modUser32.NewProc("EmptyClipboard")
	procSetClipboardData = modUser32.NewProc("SetClipboardData")

	modKernel32       = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalAlloc   = modKernel32.NewProc("GlobalAlloc")
	procGlobalLock    = modKernel32.NewProc("GlobalLock")
	procGlobalUnlock  = modKernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory = modKernel32.NewProc("RtlMoveMemory")
)

type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

// GetFileID returns a stable volume+file-index identifier on NTFS/ReFS so notes survive rename/move.
func GetFileID(path string) string {
	p, err := windows.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		return ""
	}
	handle, err := windows.CreateFile(
		p,
		0, // query metadata only without requiring read lock
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(handle)

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return ""
	}
	return fmt.Sprintf("%08x:%08x%08x", info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)
}

// IsHidden checks both dotfiles and the Windows FILE_ATTRIBUTE_HIDDEN attribute.
func IsHidden(path, name string) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, err := windows.GetFileAttributes(p)
	if err != nil {
		return false
	}
	return attrs&windows.FILE_ATTRIBUTE_HIDDEN != 0
}

func isCrossDeviceErr(err error) bool {
	return errors.Is(err, windows.ERROR_NOT_SAME_DEVICE)
}

// MoveToTrash sends a file or directory to the Windows Recycle Bin.
// Refuses relative-path pitfalls and avoids silent permanent deletion on network/removable volumes.
func MoveToTrash(path string) error {
	abs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return err
	}
	if strings.HasPrefix(abs, `\\`) {
		return fmt.Errorf("网络路径不支持安全移入回收站，已拒绝删除: %s", abs)
	}
	if vol := filepath.VolumeName(abs); len(vol) == 2 && vol[1] == ':' {
		if rootPtr, rerr := windows.UTF16PtrFromString(vol + `\`); rerr == nil {
			dt := windows.GetDriveType(rootPtr)
			if dt == windows.DRIVE_REMOTE || dt == windows.DRIVE_REMOVABLE {
				return fmt.Errorf("该驱动器（网络/可移动盘）不支持安全移入回收站，已拒绝删除: %s", abs)
			}
		}
	}

	utf16Path, err := syscall.UTF16FromString(abs)
	if err != nil {
		return err
	}
	// SHFileOperationW requires double-null-terminated string list.
	utf16Path = append(utf16Path, 0)

	const (
		foDelete           = 0x0003
		fofSilent          = 0x0004
		fofNoConfirmation  = 0x0010
		fofAllowUndo       = 0x0040
		fofNoErrorUI       = 0x0400
		fofWantNukeWarning = 0x4000
	)
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &utf16Path[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning,
	}
	ret, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if ret != 0 {
		return fmt.Errorf("移入回收站失败 (code %d)", ret)
	}
	if op.fAnyOperationsAborted != 0 {
		return fmt.Errorf("回收站操作已中止")
	}
	return nil
}

// OpenDefault opens a file, directory, or .lnk shortcut with the Windows default handler.
func OpenDefault(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(filepath.Clean(path))
	if err != nil {
		return err
	}
	ret, _, _ := procShellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0,
		0,
		windows.SW_SHOWNORMAL,
	)
	if ret <= 32 {
		return fmt.Errorf("无法使用默认程序打开 (code %d)", ret)
	}
	return nil
}

// CopyToClipboard writes UTF-16 text directly to the Windows clipboard locally,
// or uses OSC 52 when running inside an SSH session.
func CopyToClipboard(text string) error {
	if os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != "" {
		encoded := base64.StdEncoding.EncodeToString([]byte(text))
		if len(encoded) > 100000 {
			return errors.New("clipboard payload exceeds OSC 52 limit")
		}
		seq := fmt.Sprintf("\x1b]52;c;%s\x07", encoded)
		if os.Getenv("TMUX") != "" {
			seq = fmt.Sprintf("\x1bPtmux;\x1b%s\x1b\\", seq)
		} else if os.Getenv("STY") != "" {
			seq = fmt.Sprintf("\x1bP%s\x1b\\", seq)
		}
		if term.IsTerminal(int(os.Stdout.Fd())) {
			_, err := os.Stdout.WriteString(seq)
			return err
		}
		if term.IsTerminal(int(os.Stderr.Fd())) {
			_, err := os.Stderr.WriteString(seq)
			return err
		}
		return errors.New("无法在当前 SSH 会话发送 OSC 52 剪贴板序列")
	}

	const (
		cfUnicodeText = 13
		gmemMoveable  = 0x0002
	)
	utf16Text, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	size := uintptr(len(utf16Text) * 2)

	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		return fmt.Errorf("无法打开剪贴板: %w", err)
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, size)
	if hMem == 0 {
		return fmt.Errorf("分配剪贴板内存失败: %w", err)
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return fmt.Errorf("锁定剪贴板内存失败: %w", err)
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&utf16Text[0])), size)
	procGlobalUnlock.Call(hMem)

	if res, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); res == 0 {
		return fmt.Errorf("写入剪贴板失败: %w", err)
	}
	return nil
}

// ListDrives returns mounted Windows drive roots (e.g. "C:\", "D:\") using GetLogicalDrives.
func ListDrives() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil || mask == 0 {
		return nil
	}
	var drives []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) != 0 {
			drives = append(drives, fmt.Sprintf("%c:\\", 'A'+i))
		}
	}
	return drives
}
