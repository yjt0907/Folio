package preview

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yjt0907/Folio/internal/fs"
)

func TestPreviewMarkdownAndArchive(t *testing.T) {
	dir := t.TempDir()

	// Markdown
	mdPath := filepath.Join(dir, "doc.md")
	if err := os.WriteFile(mdPath, []byte("# Title\n\nHello **Folio**"), 0o644); err != nil {
		t.Fatal(err)
	}
	mdRes := Generate(fs.Entry{
		Name: "doc.md", Path: mdPath, Kind: fs.KindMarkdown, Size: 24, ModTime: time.Now(), Ext: ".md",
	}, 60, 64*1024, "catppuccin-mocha")
	if !mdRes.CanReadFullscreen || !strings.Contains(mdRes.Body, "Title") {
		t.Fatalf("unexpected markdown preview: %+v", mdRes)
	}

	// ZIP archive
	zipPath := filepath.Join(dir, "bundle.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	w, _ := zw.Create("hello.txt")
	_, _ = w.Write([]byte("world"))
	_ = zw.Close()
	_ = zf.Close()

	zipRes := Generate(fs.Entry{
		Name: "bundle.zip", Path: zipPath, Kind: fs.KindArchive, Size: 100, ModTime: time.Now(), Ext: ".zip",
	}, 60, 64*1024, "catppuccin-mocha")
	if !strings.Contains(zipRes.Body, "hello.txt") {
		t.Fatalf("expected zip listing to contain hello.txt, got: %q", zipRes.Body)
	}

	// DOCX XML extraction
	docxPath := filepath.Join(dir, "sample.docx")
	df, err := os.Create(docxPath)
	if err != nil {
		t.Fatal(err)
	}
	dw := zip.NewWriter(df)
	docXML, _ := dw.Create("word/document.xml")
	_, _ = docXML.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Folio Preview Works</w:t></w:r></w:p></w:body></w:document>`))
	_ = dw.Close()
	_ = df.Close()

	docxRes := Generate(fs.Entry{
		Name: "sample.docx", Path: docxPath, Kind: fs.KindOffice, Size: 200, ModTime: time.Now(), Ext: ".docx",
	}, 60, 64*1024, "catppuccin-mocha")
	if !strings.Contains(docxRes.Body, "Folio Preview Works") {
		t.Fatalf("expected docx text extraction, got: %q", docxRes.Body)
	}
}
