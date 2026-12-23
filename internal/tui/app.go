package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/yjt0907/Folio/internal/config"
	"github.com/yjt0907/Folio/internal/fs"
	"github.com/yjt0907/Folio/internal/notes"
	"github.com/yjt0907/Folio/internal/preview"
	"github.com/yjt0907/Folio/internal/theme"
)

type focusPane int

const (
	focusSidebar focusPane = iota
	focusFiles
	focusPreview
)

type sidebarItem struct {
	isHeader   bool
	isBookmark bool
	isDrive    bool
	label      string
	path       string
}

// Options configures the Folio TUI application instance.
type Options struct {
	StartDir string
	DataDir  string
	Config   config.Config
	Store    *notes.Store
	IsSSH    bool
}

// Model is the root Bubble Tea model for Folio.
type Model struct {
	opts  Options
	cfg   config.Config
	store *notes.Store
	theme theme.Theme

	width  int
	height int

	cwd          string
	entries      []fs.Entry
	filtered     []fs.Entry
	cursor       int
	scrollOffset int
	cursorMemory map[string]string
	selected     map[string]bool
	cutPaths     []string

	focus         focusPane
	bookmarks     []notes.Bookmark
	drives        []string
	recents       []notes.RecentDir
	sidebarItems        []sidebarItem
	sidebarCursor       int
	sidebarScrollOffset int
	driveCursor         int

	// Inline fuzzy filter
	filtering   bool
	filterInput textinput.Model
	filterQuery string

	// Preview & Note
	dirSeq             int
	previewSeq         int
	previewRes         preview.Result
	previewRenderWidth int
	previewNote        string
	previewViewport    viewport.Model

	// Fullscreen Reader
	readerActive   bool
	readerViewport viewport.Model
	readerSearch   bool
	readerQuery    string
	readerLines    []string

	// Modals
	modal            modalKind
	textInput        textinput.Model
	noteArea         textarea.Model
	modalTargetName  string
	modalTargetPath  string
	modalTargetID    string
	modalDeletePaths []string
	modalMovePaths   []string
	themeCursor      int
	themeBeforeModal string

	// Toast & exit behavior
	toastText     string
	toastIsErr    bool
	toastID       int
	syncCwdOnExit bool
	quitting      bool
}

// New creates an initialized Folio TUI model.
func New(opts Options) *Model {
	fi := textinput.New()
	fi.Prompt = "/ "
	fi.Placeholder = "输入关键词实时筛选..."
	fi.CharLimit = 128

	ti := textinput.New()
	ti.Prompt = "> "
	ti.CharLimit = 256

	na := textarea.New()
	na.Placeholder = "输入此文件/目录的备注（支持多行，Ctrl+S 保存）..."
	na.SetHeight(6)
	na.ShowLineNumbers = false

	th := theme.ByID(opts.Config.Theme)

	return &Model{
		opts:            opts,
		cfg:             opts.Config,
		store:           opts.Store,
		theme:           th,
		cwd:             filepath.Clean(opts.StartDir),
		cursorMemory:    make(map[string]string),
		selected:        make(map[string]bool),
		focus:           focusFiles,
		filterInput:     fi,
		textInput:       ti,
		noteArea:        na,
		previewViewport: viewport.New(30, 10),
		readerViewport:  viewport.New(80, 20),
		syncCwdOnExit:   opts.Config.SyncCwdOnQuit,
	}
}

// FinalDir returns the last browsed directory when the user chose to sync cwd on exit.
func (m *Model) FinalDir() (string, bool) {
	return m.cwd, m.syncCwdOnExit
}

func (m *Model) Init() tea.Cmd {
	return tea.Batch(
		m.loadDirCmd(m.cwd),
		m.loadSidebarCmd(),
	)
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if cols := m.layoutCols(); cols == 1 {
			m.focus = focusFiles
		} else if cols == 2 && m.focus == focusSidebar {
			m.focus = focusFiles
		}
		m.syncViewports()
		m.clampCursor()
		m.refreshPreviewViewportContent(false)
		return m, m.triggerPreviewCmd()

	case dirLoadedMsg:
		if msg.seq != m.dirSeq {
			return m, nil
		}
		if msg.err != nil {
			return m, m.setToast(fmt.Sprintf("读取目录失败: %v", msg.err), true)
		}
		m.cwd = msg.dir
		for i := range msg.entries {
			e := &msg.entries[i]
			norm := notes.NormalizeKeyPath(e.Path)
			if (e.FileID != "" && msg.notedIDs[e.FileID]) || msg.notedPth[norm] {
				e.HasNote = true
			}
		}
		m.entries = msg.entries
		m.selected = make(map[string]bool)
		m.applyFilter()
		// Restore remembered cursor position for this directory if present.
		if wantName, ok := m.cursorMemory[m.cwd]; ok {
			m.selectByName(wantName)
		} else {
			m.cursor = 0
		}
		m.clampCursor()
		cmds := []tea.Cmd{m.triggerPreviewCmd()}
		if m.store != nil {
			cmds = append(cmds, m.touchRecentAndReloadSidebarCmd(m.cwd))
		}
		return m, tea.Batch(cmds...)

	case previewLoadedMsg:
		if msg.seq != m.previewSeq {
			return m, nil
		}
		samePath := m.previewRes.Path != "" && m.previewRes.Path == msg.result.Path
		m.previewRes = msg.result
		m.previewRenderWidth = msg.renderWidth
		m.previewNote = msg.note
		m.refreshPreviewViewportContent(!samePath)
		if m.readerActive {
			m.populateReaderViewport(!samePath)
		}
		return m, nil

	case sidebarLoadedMsg:
		m.bookmarks = msg.bookmarks
		m.recents = msg.recents
		m.rebuildSidebarItems()
		return m, nil

	case opDoneMsg:
		var cmds []tea.Cmd
		if msg.clearCut {
			m.cutPaths = nil
		}
		if msg.toast != "" {
			cmds = append(cmds, m.setToast(msg.toast, msg.isErr))
		}
		if msg.reloadDir {
			if msg.selectName != "" {
				m.cursorMemory[m.cwd] = msg.selectName
			}
			cmds = append(cmds, m.loadDirCmd(m.cwd), m.loadSidebarCmd())
		}
		return m, tea.Batch(cmds...)

	case clearToastMsg:
		if msg.id == m.toastID {
			m.toastText = ""
			m.toastIsErr = false
		}
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case tea.MouseMsg:
		return m.handleMouse(msg)
	}

	return m, nil
}

func (m *Model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Always allow Ctrl+C emergency exit.
	if msg.String() == "ctrl+c" {
		m.syncCwdOnExit = false
		m.quitting = true
		return m, tea.Quit
	}

	if m.modal != modalNone {
		return m.handleModalKey(msg)
	}
	if m.readerActive {
		return m.handleReaderKey(msg)
	}
	if m.filtering {
		return m.handleFilterKey(msg)
	}

	key := msg.String()
	switch key {
	case "q":
		m.syncCwdOnExit = m.cfg.SyncCwdOnQuit
		m.quitting = true
		return m, tea.Quit
	case "Q":
		m.syncCwdOnExit = false
		m.quitting = true
		return m, tea.Quit
	case "?":
		m.modal = modalHelp
		return m, nil
	case "tab":
		m.cycleFocus(1)
		return m, nil
	case "shift+tab":
		m.cycleFocus(-1)
		return m, nil
	case "1":
		if m.layoutCols() == 3 {
			m.focus = focusSidebar
		} else {
			m.modal = modalBookmarksOverlay
		}
		return m, nil
	case "2":
		m.focus = focusFiles
		return m, nil
	case "3":
		if m.layoutCols() >= 2 {
			m.focus = focusPreview
		}
		return m, nil
	case "t":
		m.openThemeModal()
		return m, nil
	case ":", `\`:
		m.openGoToModal()
		return m, textinput.Blink
	case "i":
		if m.cfg.IconMode == "unicode" {
			m.cfg.IconMode = "nerd"
		} else {
			m.cfg.IconMode = "unicode"
		}
		m.saveConfigSilent()
		return m, m.setToast("图标模式已切换为: "+m.cfg.IconMode, false)
	case "R":
		return m, tea.Batch(m.loadDirCmd(m.cwd), m.loadSidebarCmd(), m.setToast("已刷新", false))
	}

	switch m.focus {
	case focusSidebar:
		return m.handleSidebarKey(msg)
	case focusPreview:
		return m.handlePreviewPaneKey(msg)
	default:
		return m.handleFileListKey(msg)
	}
}

func (m *Model) handleSidebarKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		m.moveSidebarCursor(1)
	case "k", "up":
		m.moveSidebarCursor(-1)
	case "enter", "l", "right":
		if item, ok := m.currentSidebarItem(); ok && item.path != "" {
			m.focus = focusFiles
			m.clearFilter()
			return m, m.loadDirCmd(item.path)
		}
	case "d":
		if item, ok := m.currentSidebarItem(); ok && item.isBookmark && m.store != nil {
			_ = m.store.RemoveBookmark(item.path)
			return m, tea.Batch(m.loadSidebarCmd(), m.setToast("已移除书签: "+item.label, false))
		}
	case "esc":
		m.focus = focusFiles
	}
	return m, nil
}

func (m *Model) handlePreviewPaneKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		m.previewViewport.LineDown(1)
	case "k", "up":
		m.previewViewport.LineUp(1)
	case "J":
		m.previewViewport.LineDown(3)
	case "K":
		m.previewViewport.LineUp(3)
	case "pgdown", "ctrl+d", " ":
		m.previewViewport.HalfViewDown()
	case "pgup", "ctrl+u":
		m.previewViewport.HalfViewUp()
	case "g", "home":
		m.previewViewport.GotoTop()
	case "G", "end":
		m.previewViewport.GotoBottom()
	case "enter":
		if m.previewRes.CanReadFullscreen {
			return m.openFullscreenReader()
		}
	case "n":
		m.openNoteModal()
		return m, textarea.Blink
	case "esc", "h", "left":
		m.focus = focusFiles
	}
	return m, nil
}

func (m *Model) handleFileListKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "j", "down":
		if m.moveCursor(1) {
			return m, m.triggerPreviewCmd()
		}
	case "k", "up":
		if m.moveCursor(-1) {
			return m, m.triggerPreviewCmd()
		}
	case "pgdown", "ctrl+d":
		if m.moveCursor(max(m.fileListVisibleRows()/2, 5)) {
			return m, m.triggerPreviewCmd()
		}
	case "pgup", "ctrl+u":
		if m.moveCursor(-max(m.fileListVisibleRows()/2, 5)) {
			return m, m.triggerPreviewCmd()
		}
	case "g", "home":
		if m.cursor != 0 {
			m.cursor = 0
			m.clampCursor()
			return m, m.triggerPreviewCmd()
		}
	case "G", "end":
		if len(m.filtered) > 0 && m.cursor != len(m.filtered)-1 {
			m.cursor = len(m.filtered) - 1
			m.clampCursor()
			return m, m.triggerPreviewCmd()
		}
	case "J":
		m.previewViewport.LineDown(3)
		return m, nil
	case "K":
		m.previewViewport.LineUp(3)
		return m, nil
	case "enter", "l", "right":
		return m.enterCurrentItem()
	case "h", "left", "backspace":
		return m.goParentDir()
	case "/":
		m.filtering = true
		m.filterInput.Placeholder = "输入关键词实时筛选..."
		m.filterInput.SetValue(m.filterQuery)
		m.filterInput.Focus()
		m.filterInput.CursorEnd()
		return m, textinput.Blink
	case "esc":
		if m.filterQuery != "" {
			m.clearFilter()
			return m, m.triggerPreviewCmd()
		}
		if len(m.selected) > 0 {
			m.selected = make(map[string]bool)
			return m, m.setToast("已取消多选", false)
		}
		if len(m.cutPaths) > 0 {
			m.cutPaths = nil
			return m, m.setToast("已取消剪切队列", false)
		}
	case " ":
		if e, ok := m.currentEntry(); ok {
			if m.selected[e.Path] {
				delete(m.selected, e.Path)
			} else {
				m.selected[e.Path] = true
			}
			m.moveCursor(1)
			return m, m.triggerPreviewCmd()
		}
	case "s":
		m.cfg.SortBy = nextSort(m.cfg.SortBy)
		fs.SortEntries(m.entries, m.cfg.SortBy, m.cfg.SortAsc)
		m.applyFilter()
		m.saveConfigSilent()
		return m, tea.Batch(m.triggerPreviewCmd(), m.setToast("排序: "+sortLabel(m.cfg.SortBy, m.cfg.SortAsc), false))
	case "S":
		m.cfg.SortAsc = !m.cfg.SortAsc
		fs.SortEntries(m.entries, m.cfg.SortBy, m.cfg.SortAsc)
		m.applyFilter()
		m.saveConfigSilent()
		return m, tea.Batch(m.triggerPreviewCmd(), m.setToast("排序: "+sortLabel(m.cfg.SortBy, m.cfg.SortAsc), false))
	case ".":
		m.cfg.ShowHidden = !m.cfg.ShowHidden
		m.saveConfigSilent()
		state := "隐藏"
		if m.cfg.ShowHidden {
			state = "显示"
		}
		return m, tea.Batch(m.loadDirCmd(m.cwd), m.setToast("隐藏文件: "+state, false))
	case "a":
		m.modal = modalMkdir
		m.textInput.SetValue("")
		m.textInput.Placeholder = "新文件夹名称"
		m.textInput.Focus()
		return m, textinput.Blink
	case "r":
		if e, ok := m.currentEntry(); ok {
			m.modal = modalRename
			m.modalTargetPath = e.Path
			m.modalTargetName = e.Name
			m.textInput.SetValue(e.Name)
			m.textInput.Focus()
			m.textInput.CursorEnd()
			return m, textinput.Blink
		}
	case "d":
		paths := m.actionTargetPaths()
		if len(paths) > 0 {
			m.modal = modalDeleteConfirm
			m.modalDeletePaths = paths
		}
	case "x":
		paths := m.actionTargetPaths()
		if len(paths) > 0 {
			m.cutPaths = paths
			m.selected = make(map[string]bool)
			return m, m.setToast(fmt.Sprintf("已标记移动 %d 项 — 进入目标目录后按 p 移动", len(paths)), false)
		}
	case "p":
		if len(m.cutPaths) > 0 {
			return m, m.movePathsCmd(m.cutPaths, m.cwd, true)
		}
		return m, m.setToast("剪切队列为空，请先按 x 标记文件", false)
	case "m":
		paths := m.actionTargetPaths()
		if len(paths) > 0 {
			m.modal = modalMoveDest
			m.modalMovePaths = paths
			m.textInput.SetValue(m.cwd)
			m.textInput.Focus()
			m.textInput.CursorEnd()
			return m, textinput.Blink
		}
	case "n":
		m.openNoteModal()
		return m, textarea.Blink
	case "b":
		if m.store != nil {
			added, err := m.store.ToggleBookmark(m.cwd)
			if err != nil {
				return m, m.setToast("书签操作失败: "+err.Error(), true)
			}
			msg := "已取消收藏当前目录"
			if added {
				msg = "已收藏当前目录: " + filepath.Base(m.cwd)
			}
			return m, tea.Batch(m.loadSidebarCmd(), m.setToast(msg, false))
		}
	case "o":
		if e, ok := m.currentEntry(); ok {
			if m.opts.IsSSH {
				m.modal = modalSSHOpenConfirm
				return m, nil
			}
			return m, m.openDefaultCmd(e.Path)
		}
	case "y":
		if e, ok := m.currentEntry(); ok {
			if err := fs.CopyToClipboard(e.Path); err != nil {
				return m, m.setToast("路径: "+e.Path, false)
			}
			return m, m.setToast("已复制路径: "+filepath.Base(e.Path), false)
		}
	case "c":
		cmdStr := m.currentSCPCommand()
		if cmdStr != "" {
			if err := fs.CopyToClipboard(cmdStr); err != nil {
				return m, m.setToast(cmdStr, false)
			}
			return m, m.setToast("已复制: "+cmdStr, false)
		}
	}
	return m, nil
}

func (m *Model) handleFilterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "enter":
		m.filtering = false
		m.filterInput.Blur()
		return m, m.triggerPreviewCmd()
	case "esc":
		m.filtering = false
		m.filterInput.Blur()
		m.clearFilter()
		return m, m.triggerPreviewCmd()
	case "down", "ctrl+n":
		if m.moveCursor(1) {
			return m, m.triggerPreviewCmd()
		}
		return m, nil
	case "up", "ctrl+p":
		if m.moveCursor(-1) {
			return m, m.triggerPreviewCmd()
		}
		return m, nil
	}

	var cmd tea.Cmd
	m.filterInput, cmd = m.filterInput.Update(msg)
	m.filterQuery = m.filterInput.Value()
	m.applyFilter()
	m.cursor = 0
	m.clampCursor()
	return m, tea.Batch(cmd, m.triggerPreviewCmd())
}

func (m *Model) handleReaderKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if m.readerSearch {
		switch msg.String() {
		case "enter", "esc":
			m.readerSearch = false
			m.filterInput.Blur()
			if msg.String() == "esc" {
				m.readerQuery = ""
				m.populateReaderViewport(false)
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.readerQuery = m.filterInput.Value()
		m.populateReaderViewport(false)
		return m, cmd
	}

	switch msg.String() {
	case "esc", "q", "h", "left":
		m.readerActive = false
		m.readerQuery = ""
		if e, ok := m.currentEntry(); ok && e.Kind == fs.KindMarkdown && m.previewRenderWidth != m.previewViewport.Width {
			return m, m.triggerPreviewCmd()
		}
		return m, nil
	case "j", "down":
		m.readerViewport.LineDown(1)
	case "k", "up":
		m.readerViewport.LineUp(1)
	case "J":
		m.readerViewport.LineDown(3)
	case "K":
		m.readerViewport.LineUp(3)
	case "pgdown", "ctrl+d", " ":
		m.readerViewport.HalfViewDown()
	case "pgup", "ctrl+u":
		m.readerViewport.HalfViewUp()
	case "g", "home":
		m.readerViewport.GotoTop()
	case "G", "end":
		m.readerViewport.GotoBottom()
	case "/":
		m.readerSearch = true
		m.filterInput.SetValue(m.readerQuery)
		m.filterInput.Placeholder = "页内查找关键词..."
		m.filterInput.Focus()
		return m, textinput.Blink
	case "n":
		m.openNoteModal()
		return m, textarea.Blink
	case "c":
		cmdStr := m.currentSCPCommand()
		if cmdStr != "" {
			_ = fs.CopyToClipboard(cmdStr)
			return m, m.setToast("已复制: "+cmdStr, false)
		}
	}
	return m, nil
}

func (m *Model) handleModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch m.modal {
	case modalHelp:
		if key == "esc" || key == "?" || key == "q" || key == "enter" {
			m.modal = modalNone
		}
		return m, nil

	case modalBookmarksOverlay:
		switch key {
		case "esc", "q", "1":
			m.modal = modalNone
		case "j", "down":
			m.moveSidebarCursor(1)
		case "k", "up":
			m.moveSidebarCursor(-1)
		case "enter":
			if item, ok := m.currentSidebarItem(); ok && item.path != "" {
				m.modal = modalNone
				m.clearFilter()
				return m, m.loadDirCmd(item.path)
			}
		case "d":
			if item, ok := m.currentSidebarItem(); ok && item.isBookmark && m.store != nil {
				_ = m.store.RemoveBookmark(item.path)
				return m, tea.Batch(m.loadSidebarCmd(), m.setToast("已移除书签", false))
			}
		}
		return m, nil

	case modalTheme:
		themes := theme.All()
		switch key {
		case "esc", "q":
			m.theme = theme.ByID(m.themeBeforeModal)
			m.modal = modalNone
		case "j", "down":
			m.themeCursor = (m.themeCursor + 1) % len(themes)
			m.theme = themes[m.themeCursor]
		case "k", "up":
			m.themeCursor = (m.themeCursor - 1 + len(themes)) % len(themes)
			m.theme = themes[m.themeCursor]
		case "enter":
			chosen := themes[m.themeCursor]
			m.theme = chosen
			m.cfg.Theme = chosen.ID
			m.saveConfigSilent()
			m.modal = modalNone
			return m, tea.Batch(m.triggerPreviewCmd(), m.setToast("已切换主题: "+chosen.DisplayName, false))
		}
		return m, nil

	case modalDeleteConfirm:
		switch key {
		case "esc", "n", "N":
			m.modal = modalNone
		case "y", "Y", "enter":
			paths := m.modalDeletePaths
			m.modal = modalNone
			return m, m.trashPathsCmd(paths)
		}
		return m, nil

	case modalSSHOpenConfirm:
		switch key {
		case "esc", "n":
			m.modal = modalNone
		case "c":
			m.modal = modalNone
			cmdStr := m.currentSCPCommand()
			_ = fs.CopyToClipboard(cmdStr)
			return m, m.setToast("已复制: "+cmdStr, false)
		case "o":
			m.modal = modalNone
			if e, ok := m.currentEntry(); ok {
				return m, m.openDefaultCmd(e.Path)
			}
		}
		return m, nil

	case modalMkdir:
		if key == "esc" {
			m.modal = modalNone
			return m, nil
		}
		if key == "enter" {
			name := strings.TrimSpace(m.textInput.Value())
			m.modal = modalNone
			if name == "" {
				return m, nil
			}
			return m, m.mkdirCmd(m.cwd, name)
		}
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		return m, cmd

	case modalRename:
		if key == "esc" {
			m.modal = modalNone
			return m, nil
		}
		if key == "enter" {
			newName := strings.TrimSpace(m.textInput.Value())
			src := m.modalTargetPath
			m.modal = modalNone
			if newName == "" || newName == m.modalTargetName {
				return m, nil
			}
			return m, m.renameCmd(src, newName)
		}
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		return m, cmd

	case modalMoveDest:
		if key == "esc" {
			m.modal = modalNone
			return m, nil
		}
		if key == "enter" {
			dst := strings.TrimSpace(m.textInput.Value())
			paths := m.modalMovePaths
			m.modal = modalNone
			if dst == "" {
				return m, nil
			}
			dst = resolveGoToTargetForOS(dst, m.cwd, nil, -1, runtime.GOOS == "windows")
			return m, m.movePathsCmd(paths, dst, false)
		}
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		return m, cmd

	case modalGoTo:
		switch key {
		case "esc":
			m.modal = modalNone
			return m, nil
		case "down":
			if len(m.drives) > 0 {
				m.driveCursor = (m.driveCursor + 1) % len(m.drives)
			}
			return m, nil
		case "up":
			if len(m.drives) > 0 {
				m.driveCursor = (m.driveCursor - 1 + len(m.drives)) % len(m.drives)
			}
			return m, nil
		case "enter":
			raw := strings.TrimSpace(m.textInput.Value())
			m.modal = modalNone
			target := resolveGoToTarget(raw, m.cwd, m.drives, m.driveCursor)
			if target == "" {
				return m, nil
			}
			info, err := os.Stat(target)
			if err != nil {
				return m, m.setToast("路径不存在: "+target, true)
			}
			m.clearFilter()
			if !info.IsDir() {
				parent := filepath.Dir(target)
				m.cursorMemory[parent] = filepath.Base(target)
				return m, m.loadDirCmd(parent)
			}
			return m, m.loadDirCmd(target)
		}
		var cmd tea.Cmd
		m.textInput, cmd = m.textInput.Update(msg)
		return m, cmd

	case modalNote:
		if key == "esc" {
			m.modal = modalNone
			return m, nil
		}
		if key == "ctrl+s" {
			content := m.noteArea.Value()
			fileID := m.modalTargetID
			path := m.modalTargetPath
			m.modal = modalNone
			return m, m.saveNoteCmd(fileID, path, content)
		}
		var cmd tea.Cmd
		m.noteArea, cmd = m.noteArea.Update(msg)
		return m, cmd
	}
	return m, nil
}

// ── View Rendering ──

func (m *Model) View() string {
	if m.quitting {
		return ""
	}
	if m.width < 20 || m.height < 8 {
		return "Folio: 终端窗口过小，请调大窗口尺寸"
	}

	if m.readerActive && m.modal == modalNone {
		return m.renderFullscreenReader()
	}

	header := m.renderHeaderBar()
	footer := m.renderFooterBar()

	lay := m.panelLayout()
	var mainArea string
	switch lay.cols {
	case 3:
		leftPanel := renderPanel("[1] 书签", "", m.renderSidebarBody(lay.leftW-2, lay.bodyH-2), lay.leftW, lay.bodyH, m.focus == focusSidebar, m.theme)
		midPanel := m.renderFileListPanel(lay.midW, lay.bodyH)
		rightPanel := m.renderPreviewAndNotes(lay.rightW, lay.bodyH)
		mainArea = lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, midPanel, rightPanel)

	case 2:
		midPanel := m.renderFileListPanel(lay.midW, lay.bodyH)
		rightPanel := m.renderPreviewAndNotes(lay.rightW, lay.bodyH)
		mainArea = lipgloss.JoinHorizontal(lipgloss.Top, midPanel, rightPanel)

	default:
		mainArea = m.renderFileListPanel(m.width, lay.bodyH)
	}

	screen := header + "\n" + mainArea + "\n" + footer
	if m.modal != modalNone {
		return m.renderModalOverlay(screen)
	}
	return screen
}

func (m *Model) renderHeaderBar() string {
	brand := lipgloss.NewStyle().
		Foreground(m.theme.Surface).
		Background(m.theme.Accent).
		Bold(true).
		Padding(0, 1).
		Render("Folio")

	var badges []string
	if m.opts.IsSSH {
		badges = append(badges, lipgloss.NewStyle().Foreground(m.theme.Warning).Bold(true).Render("[SSH]"))
	}
	if len(m.cutPaths) > 0 {
		badges = append(badges, lipgloss.NewStyle().Foreground(m.theme.Secondary).Bold(true).Render(fmt.Sprintf("[待移动:%d]", len(m.cutPaths))))
	}
	if len(m.selected) > 0 {
		badges = append(badges, lipgloss.NewStyle().Foreground(m.theme.Success).Bold(true).Render(fmt.Sprintf("[已选:%d]", len(m.selected))))
	}
	if m.filterQuery != "" {
		badges = append(badges, lipgloss.NewStyle().Foreground(m.theme.Accent).Render("[筛:"+truncatePlain(m.filterQuery, 12)+"]"))
	}
	badges = append(badges, lipgloss.NewStyle().Foreground(m.theme.Subtle).Render("["+sortLabel(m.cfg.SortBy, m.cfg.SortAsc)+"]"))

	rightText := strings.Join(badges, " ")
	availPath := m.width - lipgloss.Width(brand) - lipgloss.Width(rightText) - 3
	pathStr := lipgloss.NewStyle().Foreground(m.theme.Text).Bold(true).Render(truncatePathMiddle(m.cwd, max(availPath, 10)))

	gap := m.width - lipgloss.Width(brand) - lipgloss.Width(pathStr) - lipgloss.Width(rightText) - 2
	if gap < 1 {
		gap = 1
	}
	return clampLine(brand+" "+pathStr+strings.Repeat(" ", gap)+rightText, m.width)
}

func (m *Model) renderFooterBar() string {
	if m.toastText != "" {
		col := m.theme.Success
		prefix := "✓ "
		if m.toastIsErr {
			col = m.theme.Danger
			prefix = "✗ "
		}
		return clampLine(lipgloss.NewStyle().Foreground(col).Bold(true).Render(prefix+m.toastText), m.width)
	}

	k := lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true)
	d := lipgloss.NewStyle().Foreground(m.theme.Subtle)
	hint := func(key, desc string) string { return k.Render(key) + d.Render(" "+desc) }

	var parts []string
	switch {
	case m.filtering:
		parts = []string{hint("输入", "实时筛选"), hint("↑↓", "选行"), hint("Enter", "锁定"), hint("Esc", "清空")}
	case m.focus == focusSidebar:
		parts = []string{hint("j/k", "选择"), hint("Enter", "跳转"), hint("d", "移除书签"), hint("Tab", "回列表")}
	case m.focus == focusPreview:
		parts = []string{hint("↑↓/jk", "滚动"), hint("PgUp/Dn", "翻页"), hint("g/G", "首尾"), hint("Enter", "全屏阅读"), hint("n", "备注"), hint("Esc", "回列表")}
	case m.layoutCols() == 1:
		parts = []string{hint("↑↓", "移动"), hint("Enter", "进/读"), hint("←", "上级"), hint("/", "筛"), hint("1", "书签"), hint("n", "备注"), hint("?", "帮助"), hint("q", "退")}
	default:
		parts = []string{
			hint("↑↓/jk", "移动"),
			hint("J/K", "滚预览"),
			hint("Enter", "进/读"),
			hint("←", "上级"),
			hint("/", "筛选"),
			hint("n", "备注"),
			hint("b", "书签"),
			hint("x/p", "移动"),
			hint("d", "回收站"),
			hint("t", "主题"),
			hint("?", "帮助"),
			hint("q", "退出"),
		}
	}
	return clampLine(" "+strings.Join(parts, "  "), m.width)
}

func (m *Model) renderSidebarBody(width, height int) string {
	if len(m.sidebarItems) == 0 {
		return lipgloss.NewStyle().Foreground(m.theme.Muted).Render(" 按 b 收藏当前目录")
	}
	if height < 1 {
		height = 1
	}
	if m.sidebarCursor < m.sidebarScrollOffset {
		m.sidebarScrollOffset = m.sidebarCursor
	}
	if m.sidebarCursor >= m.sidebarScrollOffset+height {
		m.sidebarScrollOffset = m.sidebarCursor - height + 1
	}
	if m.sidebarScrollOffset < 0 {
		m.sidebarScrollOffset = 0
	}
	var lines []string
	end := min(len(m.sidebarItems), m.sidebarScrollOffset+height)
	for i := m.sidebarScrollOffset; i < end; i++ {
		item := m.sidebarItems[i]
		if item.isHeader {
			lines = append(lines, lipgloss.NewStyle().Foreground(m.theme.Muted).Bold(true).Render(" "+item.label))
			continue
		}
		isCurrent := pathsEqualForOS(item.path, m.cwd)
		isCursor := i == m.sidebarCursor && (m.focus == focusSidebar || m.modal == modalBookmarksOverlay)

		prefix := "  "
		if item.isBookmark {
			prefix = lipgloss.NewStyle().Foreground(m.theme.Warning).Render("★ ")
		} else if item.isDrive {
			prefix = lipgloss.NewStyle().Foreground(m.theme.Secondary).Render("◫ ")
		} else {
			prefix = lipgloss.NewStyle().Foreground(m.theme.Muted).Render("· ")
		}

		name := truncatePlain(item.label, max(width-4, 6))
		if isCursor {
			bar := lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render("▌")
			row := lipgloss.NewStyle().Background(m.theme.SelectionBg).Foreground(m.theme.SelectionFg).Bold(true).
				Render(" " + truncatePlain(item.label, max(width-3, 6)))
			lines = append(lines, bar+row)
		} else if isCurrent {
			lines = append(lines, prefix+lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render(name))
		} else {
			lines = append(lines, prefix+lipgloss.NewStyle().Foreground(m.theme.Text).Render(name))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) renderFileListPanel(width, height int) string {
	innerW := width - 2
	innerH := height - 2
	rightHint := fmt.Sprintf("%d 项", len(m.filtered))
	if len(m.filtered) != len(m.entries) {
		rightHint = fmt.Sprintf("%d/%d", len(m.filtered), len(m.entries))
	}

	var rows []string
	listRows := innerH
	if m.filtering || m.filterQuery != "" {
		filterLine := m.filterInput.View()
		if !m.filtering {
			filterLine = lipgloss.NewStyle().Foreground(m.theme.Accent).Render("/ " + m.filterQuery) +
				lipgloss.NewStyle().Foreground(m.theme.Muted).Render("  (Esc 清除)")
		}
		rows = append(rows, filterLine)
		listRows--
	}

	if len(m.filtered) == 0 {
		emptyMsg := " (空目录)"
		if m.filterQuery != "" {
			emptyMsg = " (无匹配结果，按 Esc 清除筛选)"
		}
		rows = append(rows, lipgloss.NewStyle().Foreground(m.theme.Muted).Render(emptyMsg))
	} else {
		showDate := innerW >= 46
		showSize := innerW >= 32
		end := min(len(m.filtered), m.scrollOffset+listRows)
		for i := m.scrollOffset; i < end; i++ {
			e := m.filtered[i]
			rows = append(rows, m.renderEntryRow(e, i == m.cursor, innerW, showSize, showDate))
		}
	}

	title := "[2] 文件列表"
	if m.layoutCols() == 1 {
		title = "文件列表"
	}
	return renderPanel(title, rightHint, strings.Join(rows, "\n"), width, height, m.focus == focusFiles, m.theme)
}

func (m *Model) renderEntryRow(e fs.Entry, isCursor bool, width int, showSize, showDate bool) string {
	sizeColW := 0
	dateColW := 0
	sizeStr := ""
	dateStr := ""
	if showSize {
		sizeColW = 7
		if e.IsDir {
			sizeStr = "     -"
		} else {
			sizeStr = fmt.Sprintf("%6s", fs.FormatSize(e.Size))
		}
	}
	if showDate {
		dateColW = 8
		dateStr = fmt.Sprintf("%7s", fs.FormatTime(e.ModTime))
	}

	noteMark := "  "
	if e.HasNote {
		noteMark = " ●"
	}

	prefixW := 4 // cursor/select + icon + spaces
	metaW := lipgloss.Width(noteMark) + sizeColW + dateColW
	nameW := width - prefixW - metaW
	if nameW < 8 {
		nameW = 8
	}

	displayName := e.Name
	if e.IsDir {
		displayName += "/"
	}
	displayName = truncatePlain(displayName, nameW)
	pad := nameW - lipgloss.Width(displayName)
	if pad < 0 {
		pad = 0
	}

	icon := entryIcon(e, m.cfg.IconMode)
	selMark := " "
	if m.selected[e.Path] {
		selMark = "✓"
	}

	if isCursor && m.focus == focusFiles {
		bar := lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true).Render("▌")
		rowStyle := lipgloss.NewStyle().Background(m.theme.SelectionBg).Foreground(m.theme.SelectionFg).Bold(true)
		dotStyle := lipgloss.NewStyle().Background(m.theme.SelectionBg).Foreground(m.theme.NoteDot).Bold(true)
		metaStyle := lipgloss.NewStyle().Background(m.theme.SelectionBg).Foreground(m.theme.Subtle)

		row := bar +
			rowStyle.Render(selMark+icon+" "+displayName+strings.Repeat(" ", pad)) +
			dotStyle.Render(noteMark)
		if showSize {
			row += metaStyle.Render(" " + sizeStr)
		}
		if showDate {
			row += metaStyle.Render(" " + dateStr)
		}
		return row
	}

	selSt := lipgloss.NewStyle().Foreground(m.theme.Success).Bold(true)
	nameSt := lipgloss.NewStyle().Foreground(entryColor(e, m.theme))
	if e.IsDir {
		nameSt = nameSt.Bold(true)
	}
	dotSt := lipgloss.NewStyle().Foreground(m.theme.NoteDot)
	metaSt := lipgloss.NewStyle().Foreground(m.theme.Muted)

	lead := " "
	if isCursor {
		lead = lipgloss.NewStyle().Foreground(m.theme.Muted).Render("▸")
	}
	row := lead + selSt.Render(selMark) + nameSt.Render(icon+" "+displayName+strings.Repeat(" ", pad)) + dotSt.Render(noteMark)
	if showSize {
		row += metaSt.Render(" " + sizeStr)
	}
	if showDate {
		row += metaSt.Render(" " + dateStr)
	}
	return row
}

func (m *Model) renderPreviewAndNotes(width, height int) string {
	prevH, noteH := previewPaneHeights(height)

	var hintParts []string
	if m.previewViewport.TotalLineCount() > m.previewViewport.Height {
		hintParts = append(hintParts, fmt.Sprintf("%d%%", int(m.previewViewport.ScrollPercent()*100)))
	}
	if m.previewRes.CanReadFullscreen {
		hintParts = append(hintParts, "Enter 全屏")
	}
	rightHint := strings.Join(hintParts, " · ")

	prevPanel := renderPanel("[3] 预览", rightHint, m.previewViewport.View(), width, prevH, m.focus == focusPreview, m.theme)
	if noteH == 0 {
		return prevPanel
	}

	noteBody := lipgloss.NewStyle().Foreground(m.theme.Muted).Render(" 无备注（按 n 添加）")
	if strings.TrimSpace(m.previewNote) != "" {
		noteBody = lipgloss.NewStyle().Foreground(m.theme.Text).Width(max(width-4, 10)).Render(m.previewNote)
	}
	notePanel := renderPanel("备注", "n 编辑", noteBody, width, noteH, false, m.theme)
	return lipgloss.JoinVertical(lipgloss.Left, prevPanel, notePanel)
}

func (m *Model) renderFullscreenReader() string {
	pct := int(m.readerViewport.ScrollPercent() * 100)
	headerLeft := lipgloss.NewStyle().
		Foreground(m.theme.Surface).
		Background(m.theme.Accent).
		Bold(true).
		Padding(0, 1).
		Render("阅读模式") +
		" " +
		lipgloss.NewStyle().Foreground(m.theme.Text).Bold(true).Render(truncatePlain(m.previewRes.Title, max(m.width-28, 12)))
	headerRight := lipgloss.NewStyle().Foreground(m.theme.Subtle).Render(fmt.Sprintf("%3d%%", pct))
	gap := max(m.width-lipgloss.Width(headerLeft)-lipgloss.Width(headerRight), 1)
	header := clampLine(headerLeft+strings.Repeat(" ", gap)+headerRight, m.width)

	bodyH := m.height - 2
	panel := renderPanel(m.previewRes.Title, fmt.Sprintf("%d%%", pct), m.readerViewport.View(), m.width, bodyH, true, m.theme)

	var footer string
	if m.readerSearch {
		footer = clampLine(" "+m.filterInput.View(), m.width)
	} else if m.toastText != "" {
		footer = m.renderFooterBar()
	} else {
		k := lipgloss.NewStyle().Foreground(m.theme.Accent).Bold(true)
		d := lipgloss.NewStyle().Foreground(m.theme.Subtle)
		footer = clampLine(" "+k.Render("j/k")+d.Render(" 滚行  ")+
			k.Render("PgUp/PgDn")+d.Render(" 翻页  ")+
			k.Render("g/G")+d.Render(" 首尾  ")+
			k.Render("/")+d.Render(" 查找  ")+
			k.Render("n")+d.Render(" 备注  ")+
			k.Render("c")+d.Render(" scp  ")+
			k.Render("Esc/q")+d.Render(" 返回列表"), m.width)
	}
	return header + "\n" + panel + "\n" + footer
}

// ── State & Async Commands ──

type panelRects struct {
	cols   int
	bodyH  int
	leftW  int
	midW   int
	rightW int
	prevH  int
	noteH  int
}

func previewPaneHeights(height int) (prevH, noteH int) {
	noteH = max(5, min(8, height*26/100))
	prevH = height - noteH
	if prevH < 6 {
		prevH = height
		noteH = 0
	}
	return prevH, noteH
}

func (m *Model) panelLayout() panelRects {
	bodyH := m.height - 2
	if bodyH < 5 {
		bodyH = 5
	}
	cols := m.layoutCols()
	r := panelRects{cols: cols, bodyH: bodyH}
	switch cols {
	case 3:
		r.leftW = max(22, min(30, m.width*22/100))
		r.midW = max(34, (m.width-r.leftW)*58/100)
		r.rightW = m.width - r.leftW - r.midW
		r.prevH, r.noteH = previewPaneHeights(bodyH)
	case 2:
		r.midW = max(34, m.width*54/100)
		r.rightW = m.width - r.midW
		r.prevH, r.noteH = previewPaneHeights(bodyH)
	default:
		r.midW = m.width
		r.prevH = bodyH
	}
	return r
}

func isReaderKind(kind fs.EntryKind) bool {
	switch kind {
	case fs.KindMarkdown, fs.KindCode, fs.KindPDF, fs.KindOffice, fs.KindArchive:
		return true
	default:
		return false
	}
}

func (m *Model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if msg.Action != tea.MouseActionPress {
		return m, nil
	}

	isWheelUp := msg.Button == tea.MouseButtonWheelUp
	isWheelDown := msg.Button == tea.MouseButtonWheelDown
	isLeftClick := msg.Button == tea.MouseButtonLeft
	if !isWheelUp && !isWheelDown && !isLeftClick {
		return m, nil
	}

	if m.modal != modalNone {
		if m.modal == modalBookmarksOverlay && (isWheelUp || isWheelDown) {
			if isWheelUp {
				m.moveSidebarCursor(-1)
			} else {
				m.moveSidebarCursor(1)
			}
		} else if m.modal == modalTheme && (isWheelUp || isWheelDown) {
			themes := theme.All()
			if isWheelUp {
				m.themeCursor = (m.themeCursor - 1 + len(themes)) % len(themes)
			} else {
				m.themeCursor = (m.themeCursor + 1) % len(themes)
			}
			m.theme = themes[m.themeCursor]
		}
		return m, nil
	}

	if m.readerActive {
		if isWheelUp {
			m.readerViewport.LineUp(3)
		} else if isWheelDown {
			m.readerViewport.LineDown(3)
		}
		return m, nil
	}

	lay := m.panelLayout()
	// Ignore header (row 0) and footer (last row).
	if msg.Y < 1 || msg.Y >= 1+lay.bodyH {
		return m, nil
	}

	midX := lay.leftW
	rightX := lay.leftW + lay.midW

	// Sidebar panel (3-column mode)
	if lay.cols == 3 && msg.X < midX {
		if isLeftClick {
			m.focus = focusSidebar
		} else if isWheelUp {
			m.moveSidebarCursor(-1)
		} else if isWheelDown {
			m.moveSidebarCursor(1)
		}
		return m, nil
	}

	// Preview panel (top section on right column)
	if lay.cols >= 2 && msg.X >= rightX && msg.Y < 1+lay.prevH {
		if isLeftClick {
			m.focus = focusPreview
		} else if isWheelUp {
			m.previewViewport.LineUp(3)
		} else if isWheelDown {
			m.previewViewport.LineDown(3)
		}
		return m, nil
	}

	// Note panel click ignores focus change into preview.
	if lay.cols >= 2 && msg.X >= rightX {
		return m, nil
	}

	// File list panel
	if isWheelUp {
		if m.moveCursor(-1) {
			return m, m.triggerPreviewCmd()
		}
		return m, nil
	}
	if isWheelDown {
		if m.moveCursor(1) {
			return m, m.triggerPreviewCmd()
		}
		return m, nil
	}
	if isLeftClick {
		m.focus = focusFiles
		rowStartY := 2 // header (1) + top panel border (1)
		if m.filtering || m.filterQuery != "" {
			rowStartY++
		}
		if msg.Y >= rowStartY && msg.Y < 1+lay.bodyH-1 {
			idx := m.scrollOffset + (msg.Y - rowStartY)
			if idx >= 0 && idx < len(m.filtered) && idx != m.cursor {
				m.cursor = idx
				m.clampCursor()
				return m, m.triggerPreviewCmd()
			}
		}
	}
	return m, nil
}

func (m *Model) layoutCols() int {
	switch {
	case m.width >= 110:
		return 3
	case m.width >= 72:
		return 2
	default:
		return 1
	}
}

func (m *Model) cycleFocus(delta int) {
	cols := m.layoutCols()
	if cols == 1 {
		m.focus = focusFiles
		return
	}
	order := []focusPane{focusFiles, focusPreview}
	if cols == 3 {
		order = []focusPane{focusSidebar, focusFiles, focusPreview}
	}
	idx := 0
	for i, p := range order {
		if p == m.focus {
			idx = i
			break
		}
	}
	m.focus = order[(idx+delta+len(order))%len(order)]
}

func (m *Model) fileListVisibleRows() int {
	h := m.height - 4
	if m.filtering || m.filterQuery != "" {
		h--
	}
	return max(h, 3)
}

func (m *Model) currentEntry() (fs.Entry, bool) {
	if len(m.filtered) == 0 || m.cursor < 0 || m.cursor >= len(m.filtered) {
		return fs.Entry{}, false
	}
	return m.filtered[m.cursor], true
}

func (m *Model) actionTargetPaths() []string {
	if len(m.selected) > 0 {
		out := make([]string, 0, len(m.selected))
		for _, e := range m.filtered {
			if m.selected[e.Path] {
				out = append(out, e.Path)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	if e, ok := m.currentEntry(); ok {
		return []string{e.Path}
	}
	return nil
}

func (m *Model) moveCursor(delta int) bool {
	if len(m.filtered) == 0 {
		return false
	}
	old := m.cursor
	m.cursor += delta
	m.clampCursor()
	return m.cursor != old
}

func (m *Model) clampCursor() {
	if len(m.filtered) == 0 {
		m.cursor = 0
		m.scrollOffset = 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	vis := m.fileListVisibleRows()
	if m.cursor < m.scrollOffset {
		m.scrollOffset = m.cursor
	}
	if m.cursor >= m.scrollOffset+vis {
		m.scrollOffset = m.cursor - vis + 1
	}
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
}

func (m *Model) selectByName(name string) {
	for i, e := range m.filtered {
		if e.Name == name {
			m.cursor = i
			return
		}
	}
	if runtime.GOOS == "windows" {
		for i, e := range m.filtered {
			if strings.EqualFold(e.Name, name) {
				m.cursor = i
				return
			}
		}
	}
}

func (m *Model) applyFilter() {
	m.filtered = fs.FilterEntries(m.entries, m.filterQuery)
	m.clampCursor()
}

func (m *Model) clearFilter() {
	m.filterQuery = ""
	m.filterInput.SetValue("")
	m.applyFilter()
}

func (m *Model) enterCurrentItem() (tea.Model, tea.Cmd) {
	e, ok := m.currentEntry()
	if !ok {
		return m, nil
	}
	if e.IsDir {
		m.cursorMemory[m.cwd] = e.Name
		m.clearFilter()
		return m, m.loadDirCmd(e.Path)
	}
	if e.Kind == fs.KindShortcut && e.LinkIsDir && e.LinkTarget != "" {
		m.cursorMemory[m.cwd] = e.Name
		m.clearFilter()
		return m, m.loadDirCmd(e.LinkTarget)
	}
	if m.previewRes.CanReadFullscreen && m.previewRes.Path == e.Path {
		return m.openFullscreenReader()
	}
	// Open readable text/document types directly even if async preview hasn't arrived yet.
	if m.layoutCols() == 1 || isReaderKind(e.Kind) {
		if m.previewRes.Path != e.Path {
			m.previewSeq++
			w := max(m.readerViewport.Width, max(m.width-4, 30))
			m.previewRes = preview.Generate(e, w, m.cfg.PreviewMaxBytes, m.theme.ChromaStyle)
			m.previewRenderWidth = w
			m.previewNote = ""
			if m.store != nil {
				if n, err := m.store.GetNote(e.FileID, e.Path); err == nil && n != nil {
					m.previewNote = n.Content
				}
			}
		}
		if m.previewRes.CanReadFullscreen || m.layoutCols() == 1 {
			return m.openFullscreenReader()
		}
	}
	if !m.opts.IsSSH {
		return m, m.openDefaultCmd(e.Path)
	}
	m.modal = modalSSHOpenConfirm
	return m, nil
}

func (m *Model) goParentDir() (tea.Model, tea.Cmd) {
	parent := filepath.Dir(m.cwd)
	if parent == m.cwd {
		m.openGoToModal()
		return m, textinput.Blink
	}
	m.cursorMemory[parent] = filepath.Base(m.cwd)
	m.clearFilter()
	return m, m.loadDirCmd(parent)
}

func (m *Model) openGoToModal() {
	m.drives = fs.ListDrives()
	m.driveCursor = currentMountIndex(m.cwd, m.drives, runtime.GOOS == "windows")
	if m.driveCursor < 0 {
		m.driveCursor = 0
	}
	m.modal = modalGoTo
	m.textInput.SetValue("")
	if runtime.GOOS == "windows" {
		m.textInput.Placeholder = "例如 d 或 D:\\projects"
	} else {
		m.textInput.Placeholder = "例如 ~ 或 /var/log"
	}
	m.textInput.Focus()
}

func resolveGoToTarget(raw, cwd string, drives []string, driveCursor int) string {
	return resolveGoToTargetForOS(raw, cwd, drives, driveCursor, runtime.GOOS == "windows")
}

func resolveGoToTargetForOS(raw, cwd string, drives []string, driveCursor int, isWindows bool) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		if driveCursor >= 0 && driveCursor < len(drives) {
			return drives[driveCursor]
		}
		return ""
	}
	if isWindows {
		// Shorthand: single drive letter "d" or "D:" -> "D:\"
		if len(raw) == 1 && ((raw[0] >= 'a' && raw[0] <= 'z') || (raw[0] >= 'A' && raw[0] <= 'Z')) {
			return strings.ToUpper(raw) + `:\`
		}
		if len(raw) == 2 && raw[1] == ':' && ((raw[0] >= 'a' && raw[0] <= 'z') || (raw[0] >= 'A' && raw[0] <= 'Z')) {
			return strings.ToUpper(raw) + `\`
		}
	} else if raw == "~" || strings.HasPrefix(raw, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if raw == "~" {
				return home
			}
			return filepath.Clean(filepath.Join(home, raw[2:]))
		}
	}
	if !filepath.IsAbs(raw) {
		return filepath.Clean(filepath.Join(cwd, raw))
	}
	return filepath.Clean(raw)
}

func (m *Model) syncViewports() {
	lay := m.panelLayout()
	prevW := max(lay.rightW-2, 20)
	if lay.cols == 1 {
		prevW = max(m.width-2, 20)
	}
	prevH := max(lay.prevH-2, 3)

	m.previewViewport.Width = prevW
	m.previewViewport.Height = prevH
	m.readerViewport.Width = max(m.width-2, 24)
	m.readerViewport.Height = max(m.height-4, 6)
	m.noteArea.SetWidth(max(min(m.width-10, 56), 26))
	m.textInput.Width = max(min(m.width-12, 54), 24)
}

func (m *Model) refreshPreviewViewportContent(resetScroll bool) {
	w := max(m.previewViewport.Width, 12)
	var parts []string
	metaSt := lipgloss.NewStyle().Foreground(m.theme.Subtle)
	noticeSt := lipgloss.NewStyle().Foreground(m.theme.Warning)
	divSt := lipgloss.NewStyle().Foreground(m.theme.BorderInactive)

	if len(m.previewRes.MetaLines) > 0 {
		for _, ml := range m.previewRes.MetaLines {
			parts = append(parts, " "+metaSt.Render(truncatePlain(ml, max(w-2, 10))))
		}
	}
	if m.previewRes.Notice != "" {
		parts = append(parts, wrapContentLines(" "+noticeSt.Render(m.previewRes.Notice), w))
	}
	if m.previewRes.Body != "" {
		parts = append(parts, divSt.Render(strings.Repeat("─", max(w-1, 10))))
		parts = append(parts, wrapContentLines(m.previewRes.Body, w))
	}
	m.previewViewport.SetContent(strings.Join(parts, "\n"))
	if resetScroll {
		m.previewViewport.GotoTop()
	}
}

func (m *Model) openFullscreenReader() (tea.Model, tea.Cmd) {
	m.readerActive = true
	m.readerQuery = ""
	m.readerSearch = false
	m.syncViewports()
	m.populateReaderViewport(true)
	if e, ok := m.currentEntry(); ok && e.Kind == fs.KindMarkdown && m.previewRenderWidth != m.readerViewport.Width {
		return m, m.triggerPreviewCmd()
	}
	return m, nil
}

func (m *Model) populateReaderViewport(resetScroll bool) {
	w := max(m.readerViewport.Width, 16)
	var parts []string
	metaSt := lipgloss.NewStyle().Foreground(m.theme.Subtle)
	noticeSt := lipgloss.NewStyle().Foreground(m.theme.Warning)
	for _, ml := range m.previewRes.MetaLines {
		parts = append(parts, wrapContentLines(" "+metaSt.Render(ml), w))
	}
	if m.previewRes.Notice != "" {
		parts = append(parts, wrapContentLines(" "+noticeSt.Render(m.previewRes.Notice), w))
	}
	if strings.TrimSpace(m.previewNote) != "" {
		parts = append(parts, wrapContentLines(" "+lipgloss.NewStyle().Foreground(m.theme.NoteDot).Render("备注: "+m.previewNote), w))
	}
	parts = append(parts, lipgloss.NewStyle().Foreground(m.theme.BorderInactive).Render(strings.Repeat("─", max(w-1, 12))))

	body := m.previewRes.Body
	if body == "" {
		body = "(无可渲染正文)"
	}
	if m.readerQuery != "" {
		wrapped := wrapContentLines(body, max(w-2, 12))
		q := strings.ToLower(m.readerQuery)
		hi := lipgloss.NewStyle().Background(m.theme.Warning).Foreground(m.theme.Surface).Bold(true)
		var matched []string
		for _, line := range strings.Split(wrapped, "\n") {
			plain := strings.ToLower(ansi.Strip(line))
			if strings.Contains(plain, q) {
				matched = append(matched, hi.Render("▸ ")+line)
			} else {
				matched = append(matched, "  "+line)
			}
		}
		body = strings.Join(matched, "\n")
	} else {
		body = wrapContentLines(body, w)
	}
	parts = append(parts, body)
	m.readerViewport.SetContent(strings.Join(parts, "\n"))
	if resetScroll {
		m.readerViewport.GotoTop()
	}
}

func (m *Model) openNoteModal() {
	e, ok := m.currentEntry()
	if !ok {
		return
	}
	noteContent := ""
	if m.previewRes.Path == e.Path {
		noteContent = m.previewNote
	} else if m.store != nil {
		if n, err := m.store.GetNote(e.FileID, e.Path); err == nil && n != nil {
			noteContent = n.Content
		}
	}
	m.modal = modalNote
	m.modalTargetName = e.Name
	m.modalTargetPath = e.Path
	m.modalTargetID = e.FileID
	m.noteArea.SetValue(noteContent)
	m.noteArea.Focus()
	m.noteArea.CursorEnd()
}

func (m *Model) openThemeModal() {
	m.modal = modalTheme
	m.themeBeforeModal = m.theme.ID
	themes := theme.All()
	m.themeCursor = 0
	for i, t := range themes {
		if t.ID == m.theme.ID {
			m.themeCursor = i
			break
		}
	}
}

func (m *Model) rebuildSidebarItems() {
	var items []sidebarItem
	if len(m.bookmarks) > 0 {
		items = append(items, sidebarItem{isHeader: true, label: "收藏书签"})
		for _, b := range m.bookmarks {
			items = append(items, sidebarItem{isBookmark: true, label: b.Name, path: b.Path})
		}
	}
	m.drives = fs.ListDrives()
	if len(m.drives) > 0 {
		sectionLabel := "根目录与挂载"
		if runtime.GOOS == "windows" {
			sectionLabel = "本地磁盘"
		}
		items = append(items, sidebarItem{isHeader: true, label: sectionLabel})
		for _, drv := range m.drives {
			items = append(items, sidebarItem{isDrive: true, label: drv, path: drv})
		}
	}
	if len(m.recents) > 0 {
		items = append(items, sidebarItem{isHeader: true, label: "最近访问"})
		for _, r := range m.recents {
			lbl := filepath.Base(r.Path)
			if lbl == "" || lbl == "." || lbl == string(filepath.Separator) {
				lbl = r.Path
			}
			items = append(items, sidebarItem{isBookmark: false, label: lbl, path: r.Path})
		}
	}
	m.sidebarItems = items
	if m.sidebarCursor >= len(items) || (len(items) > 0 && items[m.sidebarCursor].isHeader) {
		m.sidebarCursor = 0
		m.moveSidebarCursor(1)
	}
}

func (m *Model) moveSidebarCursor(delta int) {
	if len(m.sidebarItems) == 0 {
		return
	}
	n := len(m.sidebarItems)
	cur := m.sidebarCursor
	for step := 0; step < n; step++ {
		cur = (cur + delta + n) % n
		if !m.sidebarItems[cur].isHeader {
			m.sidebarCursor = cur
			return
		}
	}
}

func (m *Model) currentSidebarItem() (sidebarItem, bool) {
	if m.sidebarCursor < 0 || m.sidebarCursor >= len(m.sidebarItems) {
		return sidebarItem{}, false
	}
	item := m.sidebarItems[m.sidebarCursor]
	if item.isHeader {
		return sidebarItem{}, false
	}
	return item, true
}

func (m *Model) currentSCPCommand() string {
	if e, ok := m.currentEntry(); ok {
		return fs.FormatSCPCommandForEntry(m.cfg.SSHHostAlias, e.Path, e.IsDir)
	}
	return fs.FormatSCPCommandForEntry(m.cfg.SSHHostAlias, m.cwd, true)
}

func pathsEqualForOS(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

func currentMountIndex(cwd string, drives []string, isWin bool) int {
	cleanCwd := filepath.Clean(cwd)
	sep := string(filepath.Separator)
	if isWin {
		cleanCwd = strings.ToUpper(cleanCwd)
		sep = `\`
	}
	bestIdx := -1
	bestLen := -1
	for i, drv := range drives {
		d := filepath.Clean(drv)
		if isWin {
			d = strings.ToUpper(d)
		}
		matched := cleanCwd == d ||
			(d == "/" && strings.HasPrefix(cleanCwd, "/")) ||
			strings.HasPrefix(cleanCwd, d+sep) ||
			(strings.HasSuffix(d, sep) && strings.HasPrefix(cleanCwd, d))
		if matched && len(d) > bestLen {
			bestLen = len(d)
			bestIdx = i
		}
	}
	return bestIdx
}

func (m *Model) touchRecentAndReloadSidebarCmd(dir string) tea.Cmd {
	store := m.store
	return func() tea.Msg {
		if store == nil {
			return sidebarLoadedMsg{}
		}
		_ = store.TouchRecent(dir)
		bms, _ := store.ListBookmarks()
		recs, _ := store.ListRecents(8)
		return sidebarLoadedMsg{bookmarks: bms, recents: recs}
	}
}

func (m *Model) setToast(text string, isErr bool) tea.Cmd {
	m.toastID++
	m.toastText = text
	m.toastIsErr = isErr
	return clearToastAfter(m.toastID, 3*time.Second)
}

func (m *Model) saveConfigSilent() {
	if m.opts.DataDir != "" {
		_ = config.Save(m.opts.DataDir, m.cfg)
	}
}

// ── Bubble Tea Async Cmds ──

func (m *Model) loadDirCmd(dir string) tea.Cmd {
	m.dirSeq++
	seq := m.dirSeq
	showHidden := m.cfg.ShowHidden
	sortBy := m.cfg.SortBy
	sortAsc := m.cfg.SortAsc
	store := m.store

	return func() tea.Msg {
		entries, err := fs.ReadDir(dir, showHidden, sortBy, sortAsc)
		var byID, byPath map[string]bool
		if err == nil && store != nil {
			byID, byPath, _ = store.NotedSets()
		}
		return dirLoadedMsg{
			seq:      seq,
			dir:      filepath.Clean(dir),
			entries:  entries,
			notedIDs: byID,
			notedPth: byPath,
			err:      err,
		}
	}
}

func (m *Model) loadSidebarCmd() tea.Cmd {
	store := m.store
	return func() tea.Msg {
		if store == nil {
			return sidebarLoadedMsg{}
		}
		bms, _ := store.ListBookmarks()
		recs, _ := store.ListRecents(8)
		return sidebarLoadedMsg{bookmarks: bms, recents: recs}
	}
}

func (m *Model) triggerPreviewCmd() tea.Cmd {
	e, ok := m.currentEntry()
	if !ok {
		m.previewRes = preview.Result{}
		m.previewRenderWidth = 0
		m.previewNote = ""
		m.refreshPreviewViewportContent(true)
		return nil
	}
	m.previewSeq++
	seq := m.previewSeq
	w := max(m.previewViewport.Width, 30)
	if m.readerActive {
		w = max(m.readerViewport.Width, 30)
	}
	maxBytes := m.cfg.PreviewMaxBytes
	chromaStyle := m.theme.ChromaStyle
	store := m.store

	return func() tea.Msg {
		res := preview.Generate(e, w, maxBytes, chromaStyle)
		noteText := ""
		if store != nil {
			if n, err := store.GetNote(e.FileID, e.Path); err == nil && n != nil {
				noteText = n.Content
			}
		}
		return previewLoadedMsg{seq: seq, renderWidth: w, result: res, note: noteText}
	}
}

func (m *Model) mkdirCmd(parent, name string) tea.Cmd {
	return func() tea.Msg {
		if _, err := fs.CreateDir(parent, name); err != nil {
			return opDoneMsg{toast: "创建失败: " + err.Error(), isErr: true}
		}
		return opDoneMsg{toast: "已创建文件夹: " + name, reloadDir: true, selectName: name}
	}
}

func (m *Model) renameCmd(src, newName string) tea.Cmd {
	return func() tea.Msg {
		if _, err := fs.Rename(src, newName); err != nil {
			return opDoneMsg{toast: "重命名失败: " + err.Error(), isErr: true}
		}
		return opDoneMsg{toast: "已重命名为: " + newName, reloadDir: true, selectName: newName}
	}
}

func (m *Model) movePathsCmd(paths []string, dstDir string, clearCut bool) tea.Cmd {
	return func() tea.Msg {
		moved := 0
		var lastName string
		var firstErr error
		for _, p := range paths {
			if dst, err := fs.Move(p, dstDir); err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				moved++
				lastName = filepath.Base(dst)
			}
		}
		if moved == 0 && firstErr != nil {
			return opDoneMsg{toast: "移动失败: " + firstErr.Error(), isErr: true}
		}
		toast := fmt.Sprintf("已移动 %d 项到 %s", moved, filepath.Base(dstDir))
		if firstErr != nil {
			toast += "（部分失败: " + firstErr.Error() + "）"
		}
		return opDoneMsg{toast: toast, isErr: firstErr != nil, reloadDir: true, selectName: lastName, clearCut: clearCut}
	}
}

func (m *Model) trashPathsCmd(paths []string) tea.Cmd {
	return func() tea.Msg {
		deleted := 0
		var firstErr error
		for _, p := range paths {
			if err := fs.MoveToTrash(p); err != nil {
				if firstErr == nil {
					firstErr = err
				}
			} else {
				deleted++
			}
		}
		if deleted == 0 && firstErr != nil {
			return opDoneMsg{toast: "移入回收站失败: " + firstErr.Error(), isErr: true}
		}
		toast := fmt.Sprintf("已移入回收站: %d 项", deleted)
		if firstErr != nil {
			toast += "（部分失败: " + firstErr.Error() + "）"
		}
		return opDoneMsg{toast: toast, isErr: firstErr != nil, reloadDir: true}
	}
}

func (m *Model) saveNoteCmd(fileID, path, content string) tea.Cmd {
	store := m.store
	return func() tea.Msg {
		if store == nil {
			return opDoneMsg{toast: "备注存储未初始化", isErr: true}
		}
		if err := store.SetNote(fileID, path, content); err != nil {
			return opDoneMsg{toast: "保存备注失败: " + err.Error(), isErr: true}
		}
		msg := "已保存备注"
		if strings.TrimSpace(content) == "" {
			msg = "已删除备注"
		}
		return opDoneMsg{toast: msg, reloadDir: true, selectName: filepath.Base(path)}
	}
}

func (m *Model) openDefaultCmd(path string) tea.Cmd {
	return func() tea.Msg {
		if err := fs.OpenDefault(path); err != nil {
			return opDoneMsg{toast: err.Error(), isErr: true}
		}
		return opDoneMsg{toast: "已打开: " + filepath.Base(path)}
	}
}
