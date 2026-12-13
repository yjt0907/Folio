//go:build !windows

package fs

import (
	"fmt"
	"os"
	"strings"
)

func GetFileID(path string) string { return "" }

func IsHidden(_ string, name string) bool { return strings.HasPrefix(name, ".") }

func MoveToTrash(path string) error { return os.RemoveAll(path) }

func OpenDefault(path string) error { return fmt.Errorf("open not supported on this platform: %s", path) }

func CopyToClipboard(_ string) error { return fmt.Errorf("clipboard not supported on this platform") }

func ListDrives() []string { return []string{"/"} }
