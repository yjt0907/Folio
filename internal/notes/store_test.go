package notes

import (
	"path/filepath"
	"testing"
)

func TestNotesTrackAcrossRenameViaFileID(t *testing.T) {
	base := t.TempDir()
	dbPath := filepath.Join(base, "folio.db")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	oldPath := filepath.Join(base, "old.txt")
	newPath := filepath.Join(base, "renamed.txt")
	if err := store.SetNote("vol1:42", oldPath, "Important design doc"); err != nil {
		t.Fatalf("SetNote failed: %v", err)
	}

	// Simulate rename: same FileID, new path.
	got, err := store.GetNote("vol1:42", newPath)
	if err != nil {
		t.Fatalf("GetNote failed: %v", err)
	}
	if got == nil || got.Content != "Important design doc" {
		t.Fatalf("expected note to follow FileID, got %+v", got)
	}

	// Clearing content deletes note.
	if err := store.SetNote("vol1:42", newPath, "   "); err != nil {
		t.Fatalf("Clear note failed: %v", err)
	}
	got, err = store.GetNote("vol1:42", newPath)
	if err != nil || got != nil {
		t.Fatalf("expected deleted note, got %+v err=%v", got, err)
	}
}

func TestBookmarksAndRecents(t *testing.T) {
	base := t.TempDir()
	dbPath := filepath.Join(base, "folio.db")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	alpha := filepath.Join(base, "workspace", "alpha")
	beta := filepath.Join(base, "workspace", "beta")

	added, err := store.ToggleBookmark(alpha)
	if err != nil || !added {
		t.Fatalf("ToggleBookmark add failed: added=%v err=%v", added, err)
	}
	list, err := store.ListBookmarks()
	if err != nil || len(list) != 1 || list[0].Name != "alpha" {
		t.Fatalf("unexpected bookmarks: %+v err=%v", list, err)
	}

	added, err = store.ToggleBookmark(alpha)
	if err != nil || added {
		t.Fatalf("ToggleBookmark remove failed: added=%v err=%v", added, err)
	}

	if err := store.TouchRecent(beta); err != nil {
		t.Fatalf("TouchRecent failed: %v", err)
	}
	recents, err := store.ListRecents(5)
	if err != nil || len(recents) != 1 {
		t.Fatalf("unexpected recents: %+v err=%v", recents, err)
	}
}
