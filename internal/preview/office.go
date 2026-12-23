package preview

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/yjt0907/Folio/internal/fs"
)

const (
	maxOfficeXMLBytes      = 4 * 1024 * 1024
	maxSharedStringEntries = 100000
	maxOfficePreviewBytes  = 24 * 1024
)

func previewOffice(entry fs.Entry, res Result) Result {
	zr, err := zip.OpenReader(entry.Path)
	if err != nil {
		res.Notice = fmt.Sprintf("无法解析 Office 文件: %v", err)
		return res
	}
	defer zr.Close()

	var text string
	switch strings.ToLower(entry.Ext) {
	case ".docx":
		text = extractDocx(&zr.Reader)
	case ".pptx":
		text = extractPptx(&zr.Reader)
	case ".xlsx":
		text = extractXlsx(&zr.Reader)
	}

	text = strings.TrimSpace(text)
	if text == "" {
		res.Notice = "未提取到纯文本内容（本机按 o 打开，SSH 按 c 复制 scp 命令）"
		return res
	}
	if len(text) > maxOfficePreviewBytes {
		text = truncateUTF8(text, maxOfficePreviewBytes) + "\n... (内容过长已截断)"
	}
	res.Body = text
	res.CanReadFullscreen = true
	res.Notice = "纯文本提取预览（按 Enter 全屏阅读）"
	return res
}

func extractDocx(zr *zip.Reader) string {
	f := findZipFile(zr, "word/document.xml")
	if f == nil {
		return ""
	}
	rc, err := f.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()

	dec := xml.NewDecoder(io.LimitReader(rc, maxOfficeXMLBytes))
	var b strings.Builder
	var inText bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inText = true
			} else if t.Name.Local == "tab" {
				b.WriteString("\t")
			} else if t.Name.Local == "br" {
				b.WriteString("\n")
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inText = false
			} else if t.Name.Local == "p" {
				b.WriteString("\n")
			}
		case xml.CharData:
			if inText {
				b.Write(t)
			}
		}
		if b.Len() > 32*1024 {
			break
		}
	}
	return cleanExtractedText(b.String())
}

func extractPptx(zr *zip.Reader) string {
	var slides []*zip.File
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
			slides = append(slides, f)
		}
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].Name < slides[j].Name })

	var b strings.Builder
	for idx, f := range slides {
		if idx >= 30 {
			break
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		text := extractXMLTagText(rc, "t")
		_ = rc.Close()
		if text != "" {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(fmt.Sprintf("── Slide %d ──\n%s", idx+1, text))
		}
	}
	return b.String()
}

func extractXlsx(zr *zip.Reader) string {
	var shared []string
	if sf := findZipFile(zr, "xl/sharedStrings.xml"); sf != nil {
		if rc, err := sf.Open(); err == nil {
			shared = extractSharedStrings(rc)
			_ = rc.Close()
		}
	}
	sheet := findZipFile(zr, "xl/worksheets/sheet1.xml")
	if sheet == nil {
		if len(shared) > 0 {
			return strings.Join(shared, "\n")
		}
		return ""
	}
	rc, err := sheet.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()

	dec := xml.NewDecoder(io.LimitReader(rc, maxOfficeXMLBytes))
	var rows []string
	var curRow []string
	var cellType string
	var inVal bool
	var valBuf strings.Builder

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				curRow = curRow[:0]
			case "c":
				cellType = ""
				for _, a := range t.Attr {
					if a.Name.Local == "t" {
						cellType = a.Value
					}
				}
			case "v", "t":
				inVal = true
				valBuf.Reset()
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t":
				inVal = false
				raw := strings.TrimSpace(valBuf.String())
				if cellType == "s" {
					var idx int
					if _, err := fmt.Sscanf(raw, "%d", &idx); err == nil && idx >= 0 && idx < len(shared) {
						raw = shared[idx]
					}
				}
				if raw != "" {
					curRow = append(curRow, raw)
				}
			case "row":
				if len(curRow) > 0 {
					rows = append(rows, strings.Join(curRow, " | "))
				}
			}
		case xml.CharData:
			if inVal {
				valBuf.Write(t)
			}
		}
		if len(rows) >= 80 {
			break
		}
	}
	return strings.Join(rows, "\n")
}

func extractSharedStrings(r io.Reader) []string {
	dec := xml.NewDecoder(io.LimitReader(r, maxOfficeXMLBytes))
	var out []string
	var inSI, inT bool
	var buf strings.Builder
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "si" {
				inSI = true
				buf.Reset()
			} else if inSI && t.Name.Local == "t" {
				inT = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			} else if t.Name.Local == "si" {
				inSI = false
				out = append(out, buf.String())
				if len(out) >= maxSharedStringEntries {
					return out
				}
			}
		case xml.CharData:
			if inT && buf.Len() < 8192 {
				buf.Write(t)
			}
		}
	}
	return out
}

func extractXMLTagText(r io.Reader, tag string) string {
	dec := xml.NewDecoder(io.LimitReader(r, maxOfficeXMLBytes))
	var b strings.Builder
	var inTag bool
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == tag {
				inTag = true
			}
		case xml.EndElement:
			if t.Name.Local == tag {
				inTag = false
				b.WriteString("\n")
			}
		case xml.CharData:
			if inTag {
				b.Write(t)
			}
		}
		if b.Len() > 32*1024 {
			break
		}
	}
	return cleanExtractedText(b.String())
}

func truncateUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	end := maxBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end]
}

func findZipFile(zr *zip.Reader, name string) *zip.File {
	for _, f := range zr.File {
		if f.Name == name {
			return f
		}
	}
	return nil
}
