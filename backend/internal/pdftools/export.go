package pdftools

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"regexp"
	"sort"
	"strings"
)

var (
	markdownImageRefPattern = regexp.MustCompile(`!\[[^\]]*\]\(\s*<?([^)\s>]+)>?[^)]*\)`)
	inlineCodePattern       = regexp.MustCompile("`+[^`\n]*`+")
	invalidRefFragment      = regexp.MustCompile(`[\x00-\x1f\x7f]+`)
)

// ExtractImageRefs returns image targets from Markdown inline image syntax,
// skipping YAML front matter, fenced code blocks, and inline code spans. This
// mirrors the importer closely enough that images inside code samples do not
// become required assets.
func ExtractImageRefs(markdown string) []string {
	body := markdownWithoutCode(markdown)
	matches := markdownImageRefPattern.FindAllStringSubmatch(body, -1)
	refs := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) > 1 {
			refs = append(refs, match[1])
		}
	}
	return refs
}

func markdownWithoutCode(markdown string) string {
	text := strings.TrimPrefix(markdown, "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i := 1; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "---" {
				lines = lines[i+1:]
				break
			}
		}
	}
	kept := make([]string, 0, len(lines))
	var fenceChar byte
	fenceLen := 0
	for _, line := range lines {
		trimmedLeft := strings.TrimLeft(line, " ")
		indent := len(line) - len(trimmedLeft)
		if fenceChar == 0 {
			if indent <= 3 && len(trimmedLeft) >= 3 && (trimmedLeft[0] == '`' || trimmedLeft[0] == '~') {
				ch := trimmedLeft[0]
				count := 0
				for count < len(trimmedLeft) && trimmedLeft[count] == ch {
					count++
				}
				if count >= 3 && (ch == '~' || !strings.ContainsRune(trimmedLeft[count:], '`')) {
					fenceChar = ch
					fenceLen = count
					continue
				}
			}
			kept = append(kept, line)
			continue
		}
		if indent <= 3 && len(trimmedLeft) >= fenceLen && trimmedLeft[0] == fenceChar {
			count := 0
			for count < len(trimmedLeft) && trimmedLeft[count] == fenceChar {
				count++
			}
			if count >= fenceLen && strings.TrimSpace(trimmedLeft[count:]) == "" {
				fenceChar = 0
				fenceLen = 0
			}
		}
	}
	body := strings.Join(kept, "\n")
	return inlineCodePattern.ReplaceAllString(body, "")
}

// BuildImportZip builds an importer-compatible ZIP (questions.md at the root
// plus figure/<basename> for every image referenced in the current Markdown)
// from the job's stored bundle assets. Unreferenced assets, review reports,
// and other tool files are deliberately excluded.
//
// It enforces the browser importer's limits and returns *ExportError for
// client-correctable problems (invalid/missing references, oversized inputs).
func (s *Store) BuildImportZip(id int64, markdown string) ([]byte, error) {
	if len(markdown) > MaxMarkdownBytes {
		return nil, exportError("MARKDOWN_TOO_LARGE", "Markdown melebihi batas %d byte", MaxMarkdownBytes)
	}
	assets, err := s.ListAssets(id)
	if err != nil {
		return nil, err
	}
	byLowerName := make(map[string]Asset, len(assets))
	for _, asset := range assets {
		byLowerName[strings.ToLower(asset.Name)] = asset
	}

	type zipImage struct {
		asset Asset
		data  []byte
	}
	images := make([]zipImage, 0)
	seen := make(map[string]struct{})
	totalUncompressed := len(markdown)

	for _, ref := range ExtractImageRefs(markdown) {
		if !strings.HasPrefix(ref, "assets/") {
			return nil, exportError("ASSET_REFERENCE_INVALID", "Referensi gambar %q tidak didukung; gunakan assets/<nama>.png|.jpg|.jpeg|.webp", safeRefForMessage(ref))
		}
		name := strings.TrimPrefix(ref, "assets/")
		if !ValidAssetName(name) {
			return nil, exportError("ASSET_REFERENCE_INVALID", "Referensi gambar %q tidak didukung; gunakan assets/<nama>.png|.jpg|.jpeg|.webp", safeRefForMessage(ref))
		}
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists {
			continue
		}
		asset, found := byLowerName[key]
		if !found {
			return nil, exportError("ASSET_MISSING", "Aset gambar %q yang dirujuk Markdown tidak ditemukan", safeRefForMessage(ref))
		}
		if asset.Bytes > MaxImportImageBytes {
			return nil, exportError("EXPORT_TOO_LARGE", "Gambar %q melebihi batas %d MiB untuk paket impor", asset.Name, MaxImportImageBytes>>20)
		}
		data, readErr := s.readAssetBytes(id, asset.Name, MaxImportImageBytes)
		if errors.Is(readErr, ErrAssetNotFound) {
			return nil, exportError("ASSET_MISSING", "Aset gambar %q yang dirujuk Markdown tidak ditemukan", safeRefForMessage(ref))
		}
		if readErr != nil {
			return nil, readErr
		}
		seen[key] = struct{}{}
		images = append(images, zipImage{asset: asset, data: data})
	}

	if len(images) > MaxImportImages {
		return nil, exportError("EXPORT_TOO_LARGE", "Paket impor memuat %d gambar; maksimum %d gambar", len(images), MaxImportImages)
	}
	for _, image := range images {
		totalUncompressed += len(image.data)
	}
	if totalUncompressed > MaxImportTotalUncompressed {
		return nil, exportError("EXPORT_TOO_LARGE", "Total isi paket impor melebihi batas %d MiB", MaxImportTotalUncompressed>>20)
	}
	if 1+len(images) > MaxImportEntries {
		return nil, exportError("EXPORT_TOO_LARGE", "Paket impor melebihi batas %d entri", MaxImportEntries)
	}

	sort.Slice(images, func(i, j int) bool { return images[i].asset.Name < images[j].asset.Name })
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	if err := writeZipEntry(writer, "questions.md", []byte(markdown)); err != nil {
		return nil, err
	}
	for _, image := range images {
		if err := writeZipEntry(writer, "figure/"+image.asset.Name, image.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if buffer.Len() > MaxImportArchiveBytes {
		return nil, exportError("EXPORT_TOO_LARGE", "Arsip ZIP melebihi batas %d MiB", MaxImportArchiveBytes>>20)
	}
	return buffer.Bytes(), nil
}

func writeZipEntry(writer *zip.Writer, name string, data []byte) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate}
	header.SetMode(0o644)
	entry, err := writer.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = entry.Write(data)
	return err
}

func (s *Store) readAssetBytes(id int64, name string, maxBytes int64) ([]byte, error) {
	file, asset, err := s.OpenAsset(id, name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if asset.Bytes > maxBytes {
		return nil, exportError("EXPORT_TOO_LARGE", "Gambar %q melebihi batas %d MiB untuk paket impor", asset.Name, maxBytes>>20)
	}
	data, err := io.ReadAll(io.LimitReader(file, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, exportError("EXPORT_TOO_LARGE", "Gambar %q melebihi batas %d MiB untuk paket impor", asset.Name, maxBytes>>20)
	}
	return data, nil
}

func safeRefForMessage(ref string) string {
	cleaned := invalidRefFragment.ReplaceAllString(strings.ToValidUTF8(ref, ""), " ")
	return truncateRunes(cleaned, 80)
}
