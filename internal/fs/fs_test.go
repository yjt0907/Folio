package fs

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDirectoryOpsAndFilter(t *testing.T) {
	root := t.TempDir()

	// CreateDir
	sub, err := CreateDir(root, "alpha")
	if err != nil {
		t.Fatalf("CreateDir failed: %v", err)
	}
	if _, err := CreateDir(root, "../escape"); err == nil {
		t.Fatal("expected error for invalid name ../escape")
	}

	// Create files
	f1 := filepath.Join(root, "readme.md")
	f2 := filepath.Join(root, "notes_app.go")
	if err := os.WriteFile(f1, []byte("# Hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f2, []byte("package main"), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := ReadDir(root, false, "name", true)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries, got %d", len(entries))
	}
	// Directories always come first.
	if !entries[0].IsDir || entries[0].Name != "alpha" {
		t.Fatalf("expected dir alpha first, got %+v", entries[0])
	}

	// Fuzzy filter
	filtered := FilterEntries(entries, "napp")
	if len(filtered) != 1 || filtered[0].Name != "notes_app.go" {
		t.Fatalf("expected fuzzy match notes_app.go, got %+v", filtered)
	}

	// Rename
	renamed, err := Rename(f1, "GUIDE.md")
	if err != nil {
		t.Fatalf("Rename failed: %v", err)
	}
	if filepath.Base(renamed) != "GUIDE.md" {
		t.Fatalf("unexpected renamed path: %s", renamed)
	}

	// Move file into sub
	moved, err := Move(renamed, sub)
	if err != nil {
		t.Fatalf("Move failed: %v", err)
	}
	if _, err := os.Stat(moved); err != nil {
		t.Fatalf("moved file missing: %v", err)
	}

	// Prevent moving directory into itself
	if _, err := Move(sub, sub); err == nil {
		t.Fatal("expected error when moving dir into itself")
	}
}

func TestFormatSCPCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		got := FormatSCPCommand("my-pc", `D:\work\report.pdf`)
		want := `scp my-pc:'D:/work/report.pdf' ./`
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
		gotDir := FormatSCPCommandForEntry("my-pc", `D:\work\it's dir`, true)
		wantDir := `scp -r my-pc:'D:/work/it'\''s dir' ./`
		if gotDir != wantDir {
			t.Fatalf("got %q, want %q", gotDir, wantDir)
		}
		return
	}
	got := FormatSCPCommand("my-host", "/home/demo/$(id).txt")
	want := `scp my-host:'/home/demo/$(id).txt' ./`
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	gotDir := FormatSCPCommandForEntry("my-host", "/home/demo/it's dir", true)
	wantDir := `scp -r my-host:'/home/demo/it'\''s dir' ./`
	if gotDir != wantDir {
		t.Fatalf("got %q, want %q", gotDir, wantDir)
	}
}

func TestMoveRejectsDoubleDotChildName(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	child := filepath.Join(src, "..hidden")
	if err := os.MkdirAll(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Move(src, child); err == nil {
		t.Fatal("expected Move into ..hidden descendant to fail")
	}
}

func TestListDrives(t *testing.T) {
	drives := ListDrives()
	if len(drives) == 0 {
		t.Fatal("expected at least one drive root")
	}
}
