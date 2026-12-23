//go:build !windows

package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUnixMoveToTrashAndCollisionHandling(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("XDG Trash test applies to non-darwin Unix platforms")
	}

	xdg := t.TempDir()
	t.Setenv("XDG_DATA_HOME", xdg)
	work := t.TempDir()

	// Trash a file containing spaces and UTF-8 characters.
	f1 := filepath.Join(work, "测试 note.txt")
	if err := os.WriteFile(f1, []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MoveToTrash(f1); err != nil {
		t.Fatalf("MoveToTrash file failed: %v", err)
	}
	if _, err := os.Lstat(f1); !os.IsNotExist(err) {
		t.Fatalf("expected original file to be moved, stat err=%v", err)
	}

	trashed1 := filepath.Join(xdg, "Trash", "files", "测试 note.txt")
	data, err := os.ReadFile(trashed1)
	if err != nil || string(data) != "first" {
		t.Fatalf("expected trashed file content 'first', got %q err=%v", string(data), err)
	}
	info1, err := os.ReadFile(filepath.Join(xdg, "Trash", "info", "测试 note.txt.trashinfo"))
	if err != nil {
		t.Fatalf("expected .trashinfo file: %v", err)
	}
	infoStr := string(info1)
	if !strings.Contains(infoStr, "[Trash Info]") || !strings.Contains(infoStr, "DeletionDate=") || !strings.Contains(infoStr, "note.txt") {
		t.Fatalf("unexpected trashinfo content:\n%s", infoStr)
	}

	// Second file with the same name must not overwrite the first.
	if err := os.WriteFile(f1, []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MoveToTrash(f1); err != nil {
		t.Fatalf("second MoveToTrash failed: %v", err)
	}
	trashed2 := filepath.Join(xdg, "Trash", "files", "测试 note.1.txt")
	data2, err := os.ReadFile(trashed2)
	if err != nil || string(data2) != "second" {
		t.Fatalf("expected collision-free trashed file 'second', got %q err=%v", string(data2), err)
	}
	// First trashed file remains intact.
	if data1, err := os.ReadFile(trashed1); err != nil || string(data1) != "first" {
		t.Fatalf("first trashed file was clobbered: %q err=%v", string(data1), err)
	}

	// Trash a directory.
	dir := filepath.Join(work, "folder")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inner.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := MoveToTrash(dir); err != nil {
		t.Fatalf("MoveToTrash dir failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(xdg, "Trash", "files", "folder", "inner.txt")); err != nil {
		t.Fatalf("expected trashed directory contents intact: %v", err)
	}
}

func TestUnixFileIDTracksRename(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(src, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	id1 := GetFileID(src)
	if id1 == "" {
		t.Fatal("expected non-empty dev:inode file ID on Unix")
	}
	dst, err := Rename(src, "b.txt")
	if err != nil {
		t.Fatal(err)
	}
	id2 := GetFileID(dst)
	if id1 != id2 {
		t.Fatalf("expected file ID to persist across rename: %s != %s", id1, id2)
	}
}

func TestUnixValidateNameAndCaseSensitivity(t *testing.T) {
	if err := ValidateName("report:2026.txt"); err != nil {
		t.Fatalf("expected colon to be allowed on Unix, got %v", err)
	}
	for _, bad := range []string{"", ".", "..", "a/b", "bad\x00name"} {
		if err := ValidateName(bad); err == nil {
			t.Fatalf("expected error for invalid Unix name %q", bad)
		}
	}

	dir := t.TempDir()
	lower := filepath.Join(dir, "file.txt")
	upper := filepath.Join(dir, "FILE.txt")
	if err := os.WriteFile(lower, []byte("lower"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(upper, []byte("upper"), 0o644); err != nil {
		t.Fatal(err)
	}
	lowerInfo, err := os.Lstat(lower)
	if err != nil {
		t.Fatal(err)
	}
	upperInfo, err := os.Lstat(upper)
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(lowerInfo, upperInfo) {
		// Case-insensitive filesystem (e.g. default macOS APFS): case-only rename should succeed.
		if _, err := Rename(lower, "FILE.txt"); err != nil {
			t.Fatalf("expected case-only Rename to succeed on case-insensitive FS, got %v", err)
		}
	} else {
		// Case-sensitive filesystem (e.g. Linux): renaming onto a distinct file must fail.
		if _, err := Rename(lower, "FILE.txt"); err == nil {
			t.Fatal("expected Rename to refuse overwriting distinct-case file on case-sensitive FS")
		}
	}

	if drives := ListDrives(); len(drives) == 0 || drives[0] != "/" {
		t.Fatalf("expected ListDrives to start with /, got %v", drives)
	}
	if !IsHidden("", ".gitignore") || IsHidden("", "README.md") {
		t.Fatal("unexpected IsHidden result on Unix")
	}
}

func TestUnixSymlinkDirAndReadOnlyCopyRemove(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(root, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatal(err)
	}
	entries, err := ReadDir(root, false, "name", true)
	if err != nil {
		t.Fatal(err)
	}
	foundLink := false
	for _, e := range entries {
		if e.Name == "link" {
			foundLink = true
			if !e.IsDir || e.Kind != KindDir {
				t.Fatalf("expected symlink-to-dir to be classified as dir, got %+v", e)
			}
		}
	}
	if !foundLink {
		t.Fatal("expected symlink entry in ReadDir")
	}

	// Copy & remove read-only directory tree.
	roSrc := filepath.Join(root, "ro_src")
	if err := os.Mkdir(roSrc, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(roSrc, "a.txt"), []byte("data"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(roSrc, 0o555); err != nil {
		t.Fatal(err)
	}
	roDst := filepath.Join(root, "ro_dst")
	if err := copyEntryRecursive(roSrc, roDst); err != nil {
		_ = removeAllWritable(roSrc)
		t.Fatalf("copyEntryRecursive read-only dir failed: %v", err)
	}
	if err := removeAllWritable(roSrc); err != nil {
		t.Fatalf("removeAllWritable roSrc failed: %v", err)
	}
	if err := removeAllWritable(roDst); err != nil {
		t.Fatalf("removeAllWritable roDst failed: %v", err)
	}
}
