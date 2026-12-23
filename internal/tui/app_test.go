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

	// Test drive / path jump modal & platform-aware shorthand resolution
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{':'}})
	if m.modal != modalGoTo {
		t.Fatalf("expected modalGoTo, got %v", m.modal)
	}
	if got := resolveGoToTargetForOS("d", `C:\Users`, []string{`C:\`, `D:\`}, 0, true); got != `D:\` {
		t.Fatalf("expected D:\\ on Windows, got %q", got)
	}
	if got := resolveGoToTargetForOS("", `C:\Users`, []string{`C:\`, `D:\`}, 1, true); got != `D:\` {
		t.Fatalf("expected selected drive D:\\, got %q", got)
	}
	home, herr := os.UserHomeDir()
	if herr == nil && home != "" {
		if got := resolveGoToTargetForOS("~", workDir, []string{"/"}, 0, false); got != home {
			t.Fatalf("expected ~ to expand to %q on Unix, got %q", home, got)
		}
	}
	if got := resolveGoToTargetForOS("d", workDir, []string{"/"}, 0, false); got != filepath.Join(workDir, "d") {
		t.Fatalf("expected single letter d to stay relative on Unix, got %q", got)
	}
	if idx := currentMountIndex("/mnt/data/projects", []string{"/", "/mnt/d", "/mnt/data"}, false); idx != 2 {
		t.Fatalf("expected longest boundary mount match index 2, got %d", idx)
	}
}

func TestPreviewAndReaderScrollingForLongTextAndMarkdown(t *testing.T) {
	workDir := t.TempDir()
	dataDir := t.TempDir()

	// Single very long paragraph in .txt (previously clipped horizontally and unscrollable).
	longLine := strings.Repeat("这是一段用于测试终端自动换行的超长文本内容。", 40)
	if err := os.WriteFile(filepath.Join(workDir, "long.txt"), []byte(longLine), 0o644); err != nil {
		t.Fatal(err)
	}

	// Long markdown document with CRLF line endings.
	var mdBuf strings.Builder
	mdBuf.WriteString("# Scroll Test\r\n\r\n")
	for i := 1; i <= 50; i++ {
		mdBuf.WriteString("- 列表条目内容第 ")
		mdBuf.WriteString(strings.Repeat("甲乙丙丁", 4))
		mdBuf.WriteString("\r\n")
	}
	if err := os.WriteFile(filepath.Join(workDir, "guide.md"), []byte(mdBuf.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	m := New(Options{
		StartDir: workDir,
		DataDir:  dataDir,
		Config:   config.Default(),
		IsSSH:    true,
	})
	m.Update(tea.WindowSizeMsg{Width: 110, Height: 22})
	dirMsg := m.loadDirCmd(workDir)()
	m.Update(dirMsg)

	// Load preview for guide.md (first alphabetically).
	prevCmd := m.triggerPreviewCmd()
	if prevCmd == nil {
		t.Fatal("expected preview cmd for guide.md")
	}
	m.Update(prevCmd())
	if m.previewViewport.TotalLineCount() <= m.previewViewport.Height {
		t.Fatalf("expected markdown preview to overflow viewport height (%d <= %d)",
			m.previewViewport.TotalLineCount(), m.previewViewport.Height)
	}

	// Scroll preview directly from file list via J/K.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'J'}})
	if m.previewViewport.YOffset <= 0 {
		t.Fatalf("expected J to scroll preview down, got YOffset=%d", m.previewViewport.YOffset)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'K'}})
	if m.previewViewport.YOffset != 0 {
		t.Fatalf("expected K to scroll preview back to top, got YOffset=%d", m.previewViewport.YOffset)
	}

	// Scroll preview with mouse wheel even while file list is focused.
	m.Update(tea.MouseMsg{X: 100, Y: 5, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if m.previewViewport.YOffset <= 0 {
		t.Fatalf("expected mouse wheel down over preview pane to scroll, got YOffset=%d", m.previewViewport.YOffset)
	}

	// Move to long.txt and ensure wrapped single-line text becomes scrollable.
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'j'}})
	m.Update(m.triggerPreviewCmd()())
	if cur, ok := m.currentEntry(); !ok || cur.Name != "long.txt" {
		t.Fatalf("expected cursor on long.txt, got %+v", cur)
	}
	if m.previewViewport.TotalLineCount() <= m.previewViewport.Height {
		t.Fatalf("expected wrapped long.txt to overflow preview height (%d <= %d)",
			m.previewViewport.TotalLineCount(), m.previewViewport.Height)
	}

	// Press Enter on long.txt to enter fullscreen reader and scroll with wheel.
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !m.readerActive {
		t.Fatal("expected Enter on long.txt to open fullscreen reader")
	}
	m.Update(tea.MouseMsg{X: 40, Y: 10, Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
	if m.readerViewport.YOffset <= 0 && m.readerViewport.TotalLineCount() > m.readerViewport.Height {
		t.Fatalf("expected wheel down in reader to scroll, got YOffset=%d", m.readerViewport.YOffset)
	}
}
