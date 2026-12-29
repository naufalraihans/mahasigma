package pdftools

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newExportStore(t *testing.T) (*Store, int64) {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const jobID = int64(11)
	if err := store.EnsureJobDir(jobID); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.AssetsDir(jobID), 0o700); err != nil {
		t.Fatal(err)
	}
	return store, jobID
}

func writeAsset(t *testing.T, store *Store, jobID int64, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(store.AssetsDir(jobID), name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeSizedAsset(t *testing.T, store *Store, jobID int64, name string, size int64) {
	t.Helper()
	file, err := os.Create(filepath.Join(store.AssetsDir(jobID), name))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(size); err != nil {
		_ = file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func readZipEntries(t *testing.T, archive []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatalf("generated ZIP is not readable: %v", err)
	}
	entries := make(map[string][]byte, len(reader.File))
	for _, file := range reader.File {
		if file.Method != zip.Deflate && file.Method != zip.Store {
			t.Errorf("entry %q uses unsupported compression method %d", file.Name, file.Method)
		}
		if strings.HasPrefix(file.Name, "/") || strings.Contains(file.Name, "..") || strings.Contains(file.Name, `\`) {
			t.Errorf("entry %q has an unsafe name", file.Name)
		}
		handle, err := file.Open()
		if err != nil {
			t.Fatalf("open zip entry %q: %v", file.Name, err)
		}
		content, err := io.ReadAll(handle)
		_ = handle.Close()
		if err != nil {
			t.Fatalf("read zip entry %q: %v", file.Name, err)
		}
		entries[file.Name] = content
	}
	// The browser importer rejects ZIP64; small test archives must stay classic.
	if bytes.Contains(archive, []byte("PK\x06\x06")) {
		t.Error("generated ZIP unexpectedly contains ZIP64 end-of-central-directory")
	}
	return entries
}

func TestExtractImageRefsSkipsMetadataAndCode(t *testing.T) {
	markdown := strings.Join([]string{
		"---",
		"format: mahasigma-questions",
		"cover: \"![meta](assets/meta.png)\"",
		"---",
		"# Soal",
		"![Gambar utama](assets/figure-a.png)",
		"![Dengan judul](assets/figure-b.png \"judul\")",
		"![Sudut](<assets/figure-c.png>)",
		"`![inline](assets/inline.png)`",
		"```markdown",
		"![fenced](assets/fenced.png)",
		"```",
		"~~~",
		"![tilde](assets/tilde.png)",
		"~~~",
		"![Duplikat](assets/figure-a.png)",
		"Teks dengan [tautan](assets/bukan-gambar.png) biasa.",
	}, "\n")
	refs := ExtractImageRefs(markdown)
	want := []string{"assets/figure-a.png", "assets/figure-b.png", "assets/figure-c.png", "assets/figure-a.png"}
	if len(refs) != len(want) {
		t.Fatalf("ExtractImageRefs() = %v, want %v", refs, want)
	}
	for i := range want {
		if refs[i] != want[i] {
			t.Errorf("refs[%d] = %q, want %q", i, refs[i], want[i])
		}
	}
	// CRLF input must behave identically.
	crlf := strings.ReplaceAll(markdown, "\n", "\r\n")
	if got := ExtractImageRefs(crlf); len(got) != len(want) {
		t.Errorf("CRLF ExtractImageRefs() = %v, want %d refs", got, len(want))
	}
}

func TestBuildImportZipIncludesOnlyReferencedAssets(t *testing.T) {
	store, jobID := newExportStore(t)
	writeAsset(t, store, jobID, "figure-p0001-q0001-0001.png", "figure-a-bytes")
	writeAsset(t, store, jobID, "figure-p0001-q0002-0002.png", "figure-b-bytes")
	writeAsset(t, store, jobID, "figure-unreferenced.png", "should-not-ship")
	writeAsset(t, store, jobID, "page-0001.png", "preview-not-referenced")
	writeAsset(t, store, jobID, "notes.txt", "not-servable")
	// Tool side files that must never enter the import archive.
	for _, name := range []string{"README.md", "review.json", "pages.txt", "staging.md"} {
		if err := os.WriteFile(filepath.Join(store.BundleDir(jobID), name), []byte("side-file"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	markdown := strings.Join([]string{
		"---",
		"format: mahasigma-questions",
		"version: 1",
		"---",
		"## Question: q1",
		"subtest: PU",
		"type: single_choice",
		"status: draft",
		"",
		"### Stem",
		"Lihat gambar.",
		"![Gambar 1](assets/figure-p0001-q0001-0001.png)",
		"",
		"### Options",
		"- [ ] A. Satu",
		"- [ ] B. Dua",
		"",
		"## Question: q2",
		"subtest: PU",
		"type: single_choice",
		"status: draft",
		"",
		"### Stem",
		"Gambar kedua (ditulis dua kali):",
		"![Gambar 2](assets/figure-p0001-q0002-0002.png)",
		"![Gambar 2 lagi](assets/figure-p0001-q0002-0002.png)",
		"",
		"```markdown",
		"![Contoh kode](assets/figure-unreferenced.png)",
		"```",
		"",
	}, "\n")

	archive, err := store.BuildImportZip(jobID, markdown)
	if err != nil {
		t.Fatalf("BuildImportZip() error = %v", err)
	}
	if len(archive) > MaxImportArchiveBytes {
		t.Fatalf("archive size = %d, exceeds %d", len(archive), MaxImportArchiveBytes)
	}
	entries := readZipEntries(t, archive)
	if len(entries) != 3 {
		t.Fatalf("ZIP entries = %v, want exactly questions.md + 2 figures", entryNames(entries))
	}
	if got := string(entries["questions.md"]); got != markdown {
		t.Errorf("questions.md differs from current Markdown")
	}
	if got := string(entries["figure/figure-p0001-q0001-0001.png"]); got != "figure-a-bytes" {
		t.Errorf("figure 1 content = %q", got)
	}
	if got := string(entries["figure/figure-p0001-q0002-0002.png"]); got != "figure-b-bytes" {
		t.Errorf("figure 2 content = %q", got)
	}
	for _, forbidden := range []string{"figure/figure-unreferenced.png", "figure/page-0001.png", "figure/notes.txt", "README.md", "review.json", "pages.txt", "staging.md", "assets/figure-p0001-q0001-0001.png"} {
		if _, exists := entries[forbidden]; exists {
			t.Errorf("ZIP must not contain %q (entries: %v)", forbidden, entryNames(entries))
		}
	}
}

func TestBuildImportZipWithoutReferencesContainsOnlyMarkdown(t *testing.T) {
	store, jobID := newExportStore(t)
	writeAsset(t, store, jobID, "figure-unused.png", "unused")
	markdown := "---\nformat: mahasigma-questions\nversion: 1\n---\n\n## Question: q1\n### Stem\nTeks saja.\n"
	archive, err := store.BuildImportZip(jobID, markdown)
	if err != nil {
		t.Fatalf("BuildImportZip() error = %v", err)
	}
	entries := readZipEntries(t, archive)
	if len(entries) != 1 {
		t.Fatalf("ZIP entries = %v, want only questions.md", entryNames(entries))
	}
	if string(entries["questions.md"]) != markdown {
		t.Error("questions.md content mismatch")
	}
}

func TestBuildImportZipRejectsInvalidAndMissingReferences(t *testing.T) {
	store, jobID := newExportStore(t)
	writeAsset(t, store, jobID, "figure-ok.png", "ok")
	writeAsset(t, store, jobID, "vector.svg", "<svg/>")
	cases := []struct {
		name     string
		markdown string
		code     string
	}{
		{name: "external URL", markdown: "![x](https://evil.example/x.png)", code: "ASSET_REFERENCE_INVALID"},
		{name: "traversal", markdown: "![x](assets/../source.pdf)", code: "ASSET_REFERENCE_INVALID"},
		{name: "wrong prefix", markdown: "![x](figure/figure-ok.png)", code: "ASSET_REFERENCE_INVALID"},
		{name: "svg extension", markdown: "![x](assets/vector.svg)", code: "ASSET_REFERENCE_INVALID"},
		{name: "absolute path", markdown: "![x](/var/lib/mahasigma/pdf-tools/jobs/1/bundle/assets/figure-ok.png)", code: "ASSET_REFERENCE_INVALID"},
		{name: "missing asset", markdown: "![x](assets/figure-missing.png)", code: "ASSET_MISSING"},
		{name: "markdown too large", markdown: strings.Repeat("a", MaxMarkdownBytes+1), code: "MARKDOWN_TOO_LARGE"},
		{name: "markdown too large multibyte", markdown: strings.Repeat("é", MaxMarkdownBytes/2+1), code: "MARKDOWN_TOO_LARGE"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := store.BuildImportZip(jobID, test.markdown)
			var exportErr *ExportError
			if !errors.As(err, &exportErr) {
				t.Fatalf("BuildImportZip() error = %v, want *ExportError", err)
			}
			if exportErr.Code != test.code {
				t.Fatalf("ExportError.Code = %q, want %q (%s)", exportErr.Code, test.code, exportErr.Message)
			}
		})
	}
}

func TestBuildImportZipEnforcesImporterSizeAndCountLimits(t *testing.T) {
	t.Run("image over 5 MiB", func(t *testing.T) {
		store, jobID := newExportStore(t)
		writeSizedAsset(t, store, jobID, "figure-big.png", MaxImportImageBytes+1)
		_, err := store.BuildImportZip(jobID, "![x](assets/figure-big.png)")
		var exportErr *ExportError
		if !errors.As(err, &exportErr) || exportErr.Code != "EXPORT_TOO_LARGE" {
			t.Fatalf("error = %v, want EXPORT_TOO_LARGE", err)
		}
	})

	t.Run("more than 200 referenced images", func(t *testing.T) {
		store, jobID := newExportStore(t)
		var builder strings.Builder
		for i := 0; i < MaxImportImages+1; i++ {
			name := fmt.Sprintf("figure-%04d.png", i)
			writeAsset(t, store, jobID, name, "x")
			builder.WriteString("![x](assets/" + name + ")\n")
		}
		_, err := store.BuildImportZip(jobID, builder.String())
		var exportErr *ExportError
		if !errors.As(err, &exportErr) || exportErr.Code != "EXPORT_TOO_LARGE" || !strings.Contains(exportErr.Message, "maksimum 200 gambar") {
			t.Fatalf("error = %v, want EXPORT_TOO_LARGE image count", err)
		}
	})

	t.Run("total uncompressed over 64 MiB", func(t *testing.T) {
		store, jobID := newExportStore(t)
		var builder strings.Builder
		for i := 0; i < 13; i++ {
			name := fmt.Sprintf("figure-%04d.png", i)
			writeSizedAsset(t, store, jobID, name, MaxImportImageBytes)
			builder.WriteString("![x](assets/" + name + ")\n")
		}
		_, err := store.BuildImportZip(jobID, builder.String())
		var exportErr *ExportError
		if !errors.As(err, &exportErr) || exportErr.Code != "EXPORT_TOO_LARGE" || !strings.Contains(exportErr.Message, "Total isi paket impor") {
			t.Fatalf("error = %v, want EXPORT_TOO_LARGE total size", err)
		}
	})
}

func TestBuildImportZipResolvesCaseInsensitiveAssetNames(t *testing.T) {
	store, jobID := newExportStore(t)
	writeAsset(t, store, jobID, "figure-lower.png", "lower-bytes")
	archive, err := store.BuildImportZip(jobID, "![x](assets/FIGURE-LOWER.PNG)")
	if err != nil {
		t.Fatalf("BuildImportZip() error = %v", err)
	}
	entries := readZipEntries(t, archive)
	if string(entries["figure/figure-lower.png"]) != "lower-bytes" {
		t.Fatalf("ZIP entries = %v", entryNames(entries))
	}
}

func entryNames(entries map[string][]byte) []string {
	names := make([]string, 0, len(entries))
	for name := range entries {
		names = append(names, name)
	}
	return names
}
