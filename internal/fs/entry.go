package fs

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// EntryKind classifies filesystem items for rendering, previewing, and actions.
type EntryKind int

const (
	KindFile EntryKind = iota
	KindDir
	KindShortcut
	KindBrokenShortcut
	KindExecutable
	KindArchive
	KindMarkdown
	KindCode
	KindPDF
	KindOffice
	KindImage
)

// Entry represents a single item inside a directory listing.
type Entry struct {
	Name       string
	Path       string
	Kind       EntryKind
	IsDir      bool
	Size       int64
	ModTime    time.Time
	IsHidden   bool
	Ext        string
	LinkTarget string
	LinkIsDir  bool
	FileID     string
	HasNote    bool
}

var (
	execExts = map[string]bool{
		".exe": true, ".bat": true, ".cmd": true, ".ps1": true, ".msi": true, ".com": true, ".sh": true,
	}
	archiveExts = map[string]bool{
		".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".7z": true, ".rar": true, ".xz": true, ".bz2": true,
	}
	markdownExts = map[string]bool{
		".md": true, ".markdown": true, ".mdx": true,
	}
	officeExts = map[string]bool{
		".docx": true, ".xlsx": true, ".pptx": true,
	}
	imageExts = map[string]bool{
		".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true, ".webp": true, ".ico": true, ".svg": true,
	}
	codeExts = map[string]bool{
		".go": true, ".py": true, ".js": true, ".ts": true, ".tsx": true, ".jsx": true,
		".cs": true, ".c": true, ".h": true, ".cpp": true, ".hpp": true, ".rs": true,
		".java": true, ".kt": true, ".rb": true, ".php": true, ".lua": true, ".sql": true,
		".json": true, ".yaml": true, ".yml": true, ".toml": true, ".xml": true, ".ini": true,
		".html": true, ".css": true, ".scss": true, ".vue": true, ".svelte": true,
		".txt": true, ".log": true, ".csv": true, ".env": true, ".gitignore": true,
		".dockerfile": true, ".makefile": true, ".mod": true, ".sum": true, ".conf": true,
	}
)

// ClassifyKind determines the semantic kind of an entry from its metadata.
func ClassifyKind(name string, isDir bool, linkOK bool) EntryKind {
	if isDir {
		return KindDir
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == ".lnk" {
		if linkOK {
			return KindShortcut
		}
		return KindBrokenShortcut
	}
	if markdownExts[ext] {
		return KindMarkdown
	}
	if ext == ".pdf" {
		return KindPDF
	}
	if officeExts[ext] {
		return KindOffice
	}
	if imageExts[ext] {
		return KindImage
	}
	if execExts[ext] {
		return KindExecutable
	}
	if archiveExts[ext] {
		return KindArchive
	}
	if codeExts[ext] {
		return KindCode
	}
	lower := strings.ToLower(name)
	if lower == "dockerfile" || lower == "makefile" || lower == "license" || lower == "readme" {
		return KindCode
	}
	return KindFile
}

// ReadDir enumerates the immediate children of dir, resolving .lnk targets and sorting.
func ReadDir(dir string, showHidden bool, sortBy string, sortAsc bool) ([]Entry, error) {
	cleanDir := filepath.Clean(dir)
	dirEntries, err := os.ReadDir(cleanDir)
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		fullPath := filepath.Join(cleanDir, name)
		hidden := IsHidden(fullPath, name)
		if hidden && !showHidden {
			continue
		}

		info, err := de.Info()
		if err != nil {
			continue
		}

		isDir := de.IsDir()
		if !isDir && de.Type()&os.ModeSymlink != 0 {
			if targetInfo, serr := os.Stat(fullPath); serr == nil && targetInfo.IsDir() {
				isDir = true
			}
		}
		ext := strings.ToLower(filepath.Ext(name))
		var linkTarget string
		var linkExists, linkIsDir bool
		if !isDir && ext == ".lnk" {
			linkTarget, linkExists, linkIsDir = ResolveLnk(fullPath)
		}

		entry := Entry{
			Name:       name,
			Path:       fullPath,
			Kind:       ClassifyKind(name, isDir, linkExists),
			IsDir:      isDir,
			Size:       info.Size(),
			ModTime:    info.ModTime(),
			IsHidden:   hidden,
			Ext:        ext,
			LinkTarget: linkTarget,
			LinkIsDir:  linkIsDir,
			FileID:     GetFileID(fullPath),
		}
		entries = append(entries, entry)
	}

	SortEntries(entries, sortBy, sortAsc)
	return entries, nil
}

// SortEntries always keeps directories first, then sorts by the selected column.
func SortEntries(entries []Entry, sortBy string, asc bool) {
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}

		var cmp int
		switch sortBy {
		case "modified":
			if a.ModTime.Before(b.ModTime) {
				cmp = -1
			} else if a.ModTime.After(b.ModTime) {
				cmp = 1
			}
		case "size":
			if a.Size < b.Size {
				cmp = -1
			} else if a.Size > b.Size {
				cmp = 1
			}
		case "type":
			cmp = strings.Compare(a.Ext, b.Ext)
		}
		if cmp == 0 {
			cmp = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if asc {
			return cmp < 0
		}
		return cmp > 0
	})
}

// FilterEntries performs case-insensitive fuzzy matching, ranking prefix > substring > subsequence.
func FilterEntries(entries []Entry, query string) []Entry {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return entries
	}

	type scored struct {
		entry Entry
		score int
	}
	matches := make([]scored, 0, len(entries))
	for _, e := range entries {
		s := fuzzyScore(strings.ToLower(e.Name), q)
		if s > 0 {
			matches = append(matches, scored{entry: e, score: s})
		}
	}

	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if matches[i].entry.IsDir != matches[j].entry.IsDir {
			return matches[i].entry.IsDir
		}
		return strings.ToLower(matches[i].entry.Name) < strings.ToLower(matches[j].entry.Name)
	})

	out := make([]Entry, len(matches))
	for i, m := range matches {
		out[i] = m.entry
	}
	return out
}

func fuzzyScore(name, query string) int {
	if strings.HasPrefix(name, query) {
		return 300 - len(name)
	}
	if idx := strings.Index(name, query); idx >= 0 {
		return 200 - idx
	}
	// Subsequence match
	nr := []rune(name)
	qr := []rune(query)
	qi := 0
	for _, r := range nr {
		if qi < len(qr) && r == qr[qi] {
			qi++
		}
	}
	if qi == len(qr) {
		return 100 - len(nr)
	}
	return 0
}

// FormatSize formats byte sizes into compact fixed-feeling human units.
func FormatSize(size int64) string {
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case size >= gb:
		return fmt.Sprintf("%.1fG", float64(size)/float64(gb))
	case size >= mb:
		return fmt.Sprintf("%.1fM", float64(size)/float64(mb))
	case size >= kb:
		return fmt.Sprintf("%.1fK", float64(size)/float64(kb))
	default:
		return fmt.Sprintf("%dB", size)
	}
}

// FormatTime returns a compact timestamp for the file list column.
func FormatTime(t time.Time) string {
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	if t.Year() == now.Year() {
		return t.Format("01-02")
	}
	return t.Format("2006-01")
}

// FormatSCPCommand creates a shell-safe scp command for pulling a file over SSH.
func FormatSCPCommand(hostAlias, fullPath string) string {
	return FormatSCPCommandForEntry(hostAlias, fullPath, false)
}

// FormatSCPCommandForEntry creates a POSIX single-quote-escaped scp command.
// Directories automatically include -r so the pasted command works safely.
func FormatSCPCommandForEntry(hostAlias, fullPath string, isDir bool) string {
	alias := strings.TrimSpace(hostAlias)
	if alias == "" {
		alias = "<ssh-host>"
	} else {
		alias = strings.ReplaceAll(alias, "\n", "")
		alias = strings.ReplaceAll(alias, "\r", "")
		if strings.ContainsAny(alias, " \t'\"$`\\;&|()<>") {
			alias = posixSingleQuote(alias)
		}
	}
	remotePath := filepath.Clean(fullPath)
	if runtime.GOOS == "windows" {
		remotePath = filepath.ToSlash(remotePath)
	}
	flag := ""
	if isDir {
		flag = "-r "
	}
	return fmt.Sprintf("scp %s%s:%s ./", flag, alias, posixSingleQuote(remotePath))
}

func posixSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
