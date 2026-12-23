package preview

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/glamour"
	"github.com/dslipak/pdf"

	"github.com/yjt0907/Folio/internal/fs"
)

// Result holds rendered preview content and metadata for a selected entry.
type Result struct {
	Path              string
	Title             string
	MetaLines         []string
	Body              string
	Notice            string
	CanReadFullscreen bool
}

// Generate computes a terminal-friendly preview for any filesystem entry.
func Generate(entry fs.Entry, width int, maxBytes int64, chromaStyle string) Result {
	if width < 24 {
		width = 24
	}
	if maxBytes <= 0 {
		maxBytes = 512 * 1024
	}

	res := Result{
		Path:  entry.Path,
		Title: entry.Name,
		MetaLines: []string{
			fmt.Sprintf("类型: %s", kindLabel(entry)),
			fmt.Sprintf("修改: %s", entry.ModTime.Format("2006-01-02 15:04")),
		},
	}
	if !entry.IsDir {
		res.MetaLines = append(res.MetaLines, fmt.Sprintf("大小: %s (%d B)", fs.FormatSize(entry.Size), entry.Size))
	}

	switch entry.Kind {
	case fs.KindDir:
		return previewDir(entry, res)
	case fs.KindShortcut, fs.KindBrokenShortcut:
		return previewShortcut(entry, res)
	case fs.KindMarkdown:
		return previewMarkdown(entry, res, width, maxBytes)
	case fs.KindPDF:
		return previewPDF(entry, res)
	case fs.KindOffice:
		return previewOffice(entry, res)
	case fs.KindArchive:
		return previewArchive(entry, res)
	case fs.KindImage:
		return previewImage(entry, res)
	case fs.KindExecutable:
		res.Notice = "可执行程序，本地终端按 o 启动"
		return res
	default:
		return previewTextOrBinary(entry, res, maxBytes, chromaStyle)
	}
}

func kindLabel(e fs.Entry) string {
	switch e.Kind {
	case fs.KindDir:
		return "文件夹"
	case fs.KindShortcut:
		return "快捷方式 (.lnk)"
	case fs.KindBrokenShortcut:
		return "损坏的快捷方式 (.lnk)"
	case fs.KindMarkdown:
		return "Markdown 文档"
	case fs.KindPDF:
		return "PDF 文档"
	case fs.KindOffice:
		return "Office 文档 (" + strings.ToUpper(strings.TrimPrefix(e.Ext, ".")) + ")"
	case fs.KindArchive:
		return "压缩包 (" + strings.ToUpper(strings.TrimPrefix(e.Ext, ".")) + ")"
	case fs.KindImage:
		return "图片 (" + strings.ToUpper(strings.TrimPrefix(e.Ext, ".")) + ")"
	case fs.KindExecutable:
		return "可执行文件"
	case fs.KindCode:
		if e.Ext != "" {
			return "文本/代码 (" + e.Ext + ")"
		}
		return "纯文本"
	default:
		if e.Ext != "" {
			return "文件 (" + e.Ext + ")"
		}
		return "文件"
	}
}

func previewDir(entry fs.Entry, res Result) Result {
	children, err := os.ReadDir(entry.Path)
	if err != nil {
		res.Notice = fmt.Sprintf("无法读取目录: %v", err)
		return res
	}
	dirCount, fileCount := 0, 0
	var dirs, files []string
	for _, c := range children {
		if c.IsDir() {
			dirCount++
			if len(dirs) < 25 {
				dirs = append(dirs, "▸ "+c.Name()+"/")
			}
		} else {
			fileCount++
			if len(files) < 25 {
				files = append(files, "· "+c.Name())
			}
		}
	}
	res.MetaLines = append(res.MetaLines, fmt.Sprintf("内容: %d 个文件夹, %d 个文件", dirCount, fileCount))

	lines := append(dirs, files...)
	if len(lines) == 0 {
		res.Body = "(空文件夹)"
	} else {
		if len(children) > len(lines) {
			lines = append(lines, fmt.Sprintf("... 另有 %d 项", len(children)-len(lines)))
		}
		res.Body = strings.Join(lines, "\n")
	}
	return res
}

func previewShortcut(entry fs.Entry, res Result) Result {
	status := "有效"
	if entry.Kind == fs.KindBrokenShortcut {
		status = "目标不存在 (断链)"
	}
	target := entry.LinkTarget
	if target == "" {
		target = "(未解析到目标路径)"
	}
	res.MetaLines = append(res.MetaLines,
		fmt.Sprintf("状态: %s", status),
		fmt.Sprintf("目标: %s", target),
	)
	if entry.Kind == fs.KindShortcut && entry.LinkIsDir {
		res.Notice = "目标为文件夹，按 Enter 可直接跳转进入"
		sub := previewDir(fs.Entry{Path: entry.LinkTarget, Name: entry.Name, IsDir: true}, Result{})
		res.Body = sub.Body
	} else if entry.Kind == fs.KindShortcut {
		res.Notice = "移动/重命名仅作用于 .lnk 本身，不改动目标程序"
	}
	return res
}

func previewMarkdown(entry fs.Entry, res Result, width int, maxBytes int64) Result {
	raw, truncated, err := readLimited(entry.Path, maxBytes)
	if err != nil {
		res.Notice = fmt.Sprintf("读取失败: %v", err)
		return res
	}
	res.CanReadFullscreen = true
	if truncated {
		res.Notice = fmt.Sprintf("文件较大，仅渲染前 %s", fs.FormatSize(maxBytes))
	}

	// Never use WithAutoStyle() inside Bubble Tea: OSC terminal queries block or corrupt input over SSH.
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(width-2),
	)
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	if err != nil {
		res.Body = content
		return res
	}
	rendered, err := r.Render(content)
	if err != nil {
		res.Body = content
		return res
	}
	res.Body = strings.Trim(rendered, "\n")
	return res
}

func previewTextOrBinary(entry fs.Entry, res Result, maxBytes int64, chromaStyle string) Result {
	raw, truncated, err := readLimited(entry.Path, maxBytes)
	if err != nil {
		res.Notice = fmt.Sprintf("读取失败: %v", err)
		return res
	}
	if len(raw) == 0 {
		res.Body = "(空文件)"
		res.CanReadFullscreen = true
		return res
	}
	if isBinary(raw) {
		res.Notice = "二进制文件，终端不直接渲染内容（本机按 o 打开，SSH 按 c 复制 scp 命令）"
		return res
	}

	res.CanReadFullscreen = true
	if truncated {
		res.Notice = fmt.Sprintf("已截断，仅展示前 %s", fs.FormatSize(maxBytes))
	}

	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	// Keep preview snappy for large syntax-highlighted code files while showing
	// full plain-text files (.txt/.log) up to maxBytes.
	ext := strings.ToLower(entry.Ext)
	hasHighlighter := ext != ".txt" && ext != ".log" && lexers.Match(entry.Name) != nil
	lines := strings.Split(text, "\n")
	if hasHighlighter && len(lines) > 400 {
		text = strings.Join(lines[:400], "\n")
		res.Notice = fmt.Sprintf("共 %d 行，预览前 400 行", len(lines))
	}

	if hasHighlighter {
		res.Body = highlightCode(entry.Name, text, chromaStyle)
	} else {
		res.Body = strings.TrimRight(text, "\n")
	}
	return res
}

func highlightCode(filename, code, styleName string) string {
	lexer := lexers.Match(filename)
	if lexer == nil {
		return code
	}
	formatter := formatters.Get("terminal16m")
	if formatter == nil {
		return code
	}
	style := styles.Get(styleName)
	if style == nil {
		style = styles.Fallback
	}
	it, err := lexer.Tokenise(nil, code)
	if err != nil {
		return code
	}
	var buf bytes.Buffer
	if err := formatter.Format(&buf, style, it); err != nil {
		return code
	}
	return strings.TrimRight(buf.String(), "\n")
}

func previewPDF(entry fs.Entry, res Result) (out Result) {
	out = res
	defer func() {
		if r := recover(); r != nil {
			out.Notice = "PDF 结构复杂，纯文本提取跳过（本机按 o 打开，SSH 按 c 复制 scp 命令）"
		}
	}()

	f, err := os.Open(entry.Path)
	if err != nil {
		out.Notice = fmt.Sprintf("无法打开 PDF: %v", err)
		return out
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		out.Notice = fmt.Sprintf("无法读取 PDF 信息: %v", err)
		return out
	}
	reader, err := pdf.NewReader(f, stat.Size())
	if err != nil {
		out.Notice = fmt.Sprintf("无法解析 PDF: %v", err)
		return out
	}

	totalPages := reader.NumPage()
	out.MetaLines = append(out.MetaLines, fmt.Sprintf("页数: %d 页", totalPages))

	maxPages := totalPages
	if maxPages > 12 {
		maxPages = 12
	}

	var b strings.Builder
	for i := 1; i <= maxPages; i++ {
		p := reader.Page(i)
		if p.V.IsNull() {
			continue
		}
		txt, err := p.GetPlainText(nil)
		if err != nil {
			continue
		}
		cleaned := cleanExtractedText(txt)
		if cleaned != "" {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(fmt.Sprintf("── 第 %d 页 ──\n", i))
			b.WriteString(cleaned)
		}
		if b.Len() > 24*1024 {
			break
		}
	}

	extracted := strings.TrimSpace(b.String())
	if extracted == "" {
		out.Notice = "未检测到可提取文字（可能为扫描版图片 PDF）；本机按 o 打开，SSH 按 c 生成 scp 命令"
		return out
	}

	out.Body = extracted
	out.CanReadFullscreen = true
	if totalPages > maxPages {
		out.Notice = fmt.Sprintf("已提取前 %d / %d 页纯文本供终端阅读", maxPages, totalPages)
	} else {
		out.Notice = "纯文本提取视图（按 Enter 全屏阅读）"
	}
	return out
}

func previewArchive(entry fs.Entry, res Result) Result {
	ext := strings.ToLower(entry.Ext)
	if ext == ".zip" {
		zr, err := zip.OpenReader(entry.Path)
		if err != nil {
			res.Notice = fmt.Sprintf("无法读取 ZIP: %v", err)
			return res
		}
		defer zr.Close()

		res.MetaLines = append(res.MetaLines, fmt.Sprintf("条目: %d 项", len(zr.File)))
		var lines []string
		limit := 120
		for i, f := range zr.File {
			if i >= limit {
				lines = append(lines, fmt.Sprintf("... 另有 %d 项", len(zr.File)-limit))
				break
			}
			if f.FileInfo().IsDir() {
				lines = append(lines, "▸ "+f.Name)
			} else {
				lines = append(lines, fmt.Sprintf("· %-36s %s", f.Name, fs.FormatSize(int64(f.UncompressedSize64))))
			}
		}
		res.Body = strings.Join(lines, "\n")
		res.CanReadFullscreen = true
		return res
	}

	if ext == ".tgz" || strings.HasSuffix(strings.ToLower(entry.Name), ".tar.gz") {
		f, err := os.Open(entry.Path)
		if err != nil {
			res.Notice = fmt.Sprintf("无法打开压缩包: %v", err)
			return res
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			res.Notice = fmt.Sprintf("无法解压 GZIP: %v", err)
			return res
		}
		defer gz.Close()

		tr := tar.NewReader(gz)
		var lines []string
		count := 0
		truncated := false
		for {
			hdr, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				break
			}
			count++
			if len(lines) < 120 {
				if hdr.Typeflag == tar.TypeDir {
					lines = append(lines, "▸ "+hdr.Name)
				} else {
					lines = append(lines, fmt.Sprintf("· %-36s %s", hdr.Name, fs.FormatSize(hdr.Size)))
				}
			} else {
				truncated = true
				break
			}
		}
		if truncated {
			res.MetaLines = append(res.MetaLines, "条目: 120+ 项")
			lines = append(lines, "... (仅展示前 120 项)")
		} else {
			res.MetaLines = append(res.MetaLines, fmt.Sprintf("条目: %d 项", count))
		}
		res.Body = strings.Join(lines, "\n")
		res.CanReadFullscreen = true
		return res
	}

	res.Notice = "此压缩格式暂仅显示元信息"
	return res
}

func previewImage(entry fs.Entry, res Result) Result {
	f, err := os.Open(entry.Path)
	if err == nil {
		defer f.Close()
		if cfg, format, derr := image.DecodeConfig(f); derr == nil {
			res.MetaLines = append(res.MetaLines,
				fmt.Sprintf("尺寸: %d × %d px", cfg.Width, cfg.Height),
				fmt.Sprintf("格式: %s", strings.ToUpper(format)),
			)
		}
	}
	res.Notice = "图片文件在终端仅展示元信息（本机按 o 打开，SSH 按 c 生成 scp 命令）"
	return res
}

func readLimited(path string, maxBytes int64) ([]byte, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) > maxBytes {
		return data[:maxBytes], true, nil
	}
	return data, false, nil
}

func isBinary(data []byte) bool {
	sample := data
	if len(sample) > 512 {
		sample = sample[:512]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		return true
	}
	return !utf8.Valid(sample) && countControlBytes(sample) > len(sample)/5
}

func countControlBytes(b []byte) int {
	n := 0
	for _, c := range b {
		if c < 0x09 || (c > 0x0D && c < 0x20) {
			n++
		}
	}
	return n
}

func cleanExtractedText(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, "\n")
}
