package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/yjt0907/Folio/internal/config"
	"github.com/yjt0907/Folio/internal/notes"
)

func TestModelNavigationFilterAndResponsiveViews(t *testing.T) {
	workDir := t.TempDir()
	dataDir := t.TempDir()

	if err := os.Mkdir(filepath.Join(workDir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "README.md"), []byte("# Folio\nHello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "notes.txt"), []byte("plain note"), 0o644); err != nil {
		t.Fatal(err)
	}

	store, err := notes.Open(filepath.Join(dataDir, "folio.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	m := New(Options{
		StartDir: workDir,
		DataDir:  dataDir,
		Config:   config.Default(),
		Store:    store,
		IsSSH:    true,
	})

	// Simulate window size across 3-col, 2-col, and 1-col breakpoints.
	for _, size := range [][2]int{{130, 36}, {90, 30}, {52, 24}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		cmd := m.loadDirCmd(workDir)
		msg := cmd()
		m.Update(msg)

		view := m.View()
		if !strings.Contains(view, "Folio") || !strings.Contains(view, "[SSH]") {
			t.Fatalf("expected header in view for %dx%d", size[0], size[1])
		}
		if !strings.Contains(view, "docs/") {
			t.Fatalf("expected docs/ entry in view for %dx%d", size[0], size[1])
		}
	}

	// Test cursor down & live filter
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 32})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.filtered) != 1 || m.filtered[0].Name != "README.md" {
		t.Fatalf("expected filtered README.md, got %+v", m.filtered)
	}

	// Test theme modal opens and renders cleanly
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m.modal != modalTheme {
		t.Fatalf("expected modalTheme, got %v", m.modal)
	}
	if !strings.Contains(m.View(), "Catppuccin") {
		t.Fatal("expected theme modal to list Catppuccin")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.modal != modalNone {
		t.Fatal("expected Esc to close modal")
	}

	// Test drive / path jump modal & shorthand resolution
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	if m.modal != modalGoTo {
		t.Fatalf("expected modalGoTo, got %v", m.modal)
	}
	if got := resolveGoToTarget("d", `C:\Users`, []string{`C:\`, `D:\`}, 0); got != `D:\` {
		t.Fatalf("expected D:\\, got %q", got)
	}
	if got := resolveGoToTarget("", `C:\Users`, []string{`C:\`, `D:\`}, 1); got != `D:\` {
		t.Fatalf("expected selected drive D:\\, got %q", got)
	}
}
