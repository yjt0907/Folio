package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/yjt0907/Folio/internal/fs"
	"github.com/yjt0907/Folio/internal/notes"
	"github.com/yjt0907/Folio/internal/preview"
)

type dirLoadedMsg struct {
	seq      int
	dir      string
	entries  []fs.Entry
	notedIDs map[string]bool
	notedPth map[string]bool
	err      error
}

type previewLoadedMsg struct {
	seq         int
	renderWidth int
	result      preview.Result
	note        string
}

type sidebarLoadedMsg struct {
	bookmarks []notes.Bookmark
	recents   []notes.RecentDir
}

type opDoneMsg struct {
	toast      string
	isErr      bool
	reloadDir  bool
	selectName string
	clearCut   bool
}

type clearToastMsg struct {
	id int
}

func clearToastAfter(id int, d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg {
		return clearToastMsg{id: id}
	})
}
