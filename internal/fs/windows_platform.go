//go:build windows

package fs

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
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

// MoveToTrash sends a file or directory to the Windows Recycle Bin.
func MoveToTrash(path string) error {
	clean := filepath.Clean(path)
	utf16Path, err := syscall.UTF16FromString(clean)
	if err != nil {
		return err
	}
	// SHFileOperationW requires double-null-terminated string list.
	utf16Path = append(utf16Path, 0)

	const (
		foDelete          = 0x0003
		fofSilent         = 0x0004
		fofNoConfirmation = 0x0010
		fofAllowUndo      = 0x0040
		fofNoErrorUI      = 0x0400
	)
	op := shFileOpStruct{
		wFunc:  foDelete,
		pFrom:  &utf16Path[0],
		fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI,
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

// CopyToClipboard writes UTF-16 text directly to the Windows clipboard without spawning subprocesses.
func CopyToClipboard(text string) error {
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
