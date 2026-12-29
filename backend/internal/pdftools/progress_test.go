package pdftools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestParseProgressSanitizesAndClamps(t *testing.T) {
	progress, ok := ParseProgress([]byte(`{"stage":"vision_extract","current":2,"total":5,"message":"  Memproses\n halaman 2-3  "}`))
	if !ok {
		t.Fatal("ParseProgress() rejected valid payload")
	}
	if progress.Stage != "vision_extract" || progress.Current != 2 || progress.Total != 5 || progress.Message != "Memproses halaman 2-3" {
		t.Fatalf("ParseProgress() = %+v", progress)
	}
}

func TestParseProgressToleratesInvalidPayloads(t *testing.T) {
	cases := map[string]string{
		"invalid json":    `{"stage":`,
		"empty stage":     `{"stage":"   ","current":1,"total":2}`,
		"wrong type":      `{"stage":"x","current":"1"}`,
		"not an object":   `[{"stage":"x"}]`,
		"missing stage":   `{"current":1,"total":2}`,
		"empty document":  ``,
		"numeric stage":   `{"stage":5}`,
		"truncated write": `{"stage":"vision","cur`,
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			if _, ok := ParseProgress([]byte(payload)); ok {
				t.Fatalf("ParseProgress(%q) accepted invalid payload", payload)
			}
		})
	}
}

func TestParseProgressClampsAndTruncates(t *testing.T) {
	progress, ok := ParseProgress([]byte(`{"stage":"` + strings.Repeat("s", 200) + `","current":-4,"total":999999999999,"message":"` + strings.Repeat("m", 900) + `"}`))
	if !ok {
		t.Fatal("ParseProgress() rejected payload with out-of-range counters")
	}
	if progress.Current != 0 {
		t.Errorf("Current = %d, want 0", progress.Current)
	}
	if progress.Total != maxProgressCounter {
		t.Errorf("Total = %d, want %d", progress.Total, maxProgressCounter)
	}
	if utf8.RuneCountInString(progress.Stage) != maxProgressStage {
		t.Errorf("Stage runes = %d, want %d", utf8.RuneCountInString(progress.Stage), maxProgressStage)
	}
	if utf8.RuneCountInString(progress.Message) != maxProgressMessage {
		t.Errorf("Message runes = %d, want %d", utf8.RuneCountInString(progress.Message), maxProgressMessage)
	}

	progress, ok = ParseProgress([]byte(`{"stage":"x","current":9,"total":3}`))
	if !ok || progress.Current != 3 {
		t.Fatalf("current > total not clamped to total: %+v (ok=%v)", progress, ok)
	}
}

func TestSanitizeProgressTextRedactsSecretAndControls(t *testing.T) {
	cleaned := SanitizeProgressText("line\x00 one\n\tsecret-key-123\x1b[31m", 500, "secret-key-123")
	if strings.Contains(cleaned, "secret-key-123") || strings.Contains(cleaned, "\x1b") || strings.Contains(cleaned, "\x00") {
		t.Fatalf("SanitizeProgressText() leaked secret/control: %q", cleaned)
	}
	if !strings.Contains(cleaned, "[REDACTED]") {
		t.Fatalf("SanitizeProgressText() = %q, want [REDACTED]", cleaned)
	}
}

func TestReadProgressFileToleratesMissingAndInvalidFiles(t *testing.T) {
	dir := t.TempDir()
	if _, ok := ReadProgressFile(filepath.Join(dir, "missing.json")); ok {
		t.Fatal("missing progress file must be ignored")
	}

	invalidPath := filepath.Join(dir, "invalid.json")
	if err := os.WriteFile(invalidPath, []byte(`{"stage":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadProgressFile(invalidPath); ok {
		t.Fatal("invalid progress JSON must be ignored")
	}

	oversizedPath := filepath.Join(dir, "oversized.json")
	oversized := `{"stage":"x","message":"` + strings.Repeat("a", maxProgressFileBytes) + `"}`
	if err := os.WriteFile(oversizedPath, []byte(oversized), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadProgressFile(oversizedPath); ok {
		t.Fatal("oversized progress file must be ignored")
	}

	validPath := filepath.Join(dir, "progress.json")
	if err := os.WriteFile(validPath, []byte(`{"stage":"rendering","current":1,"total":4}`), 0o600); err != nil {
		t.Fatal(err)
	}
	progress, ok := ReadProgressFile(validPath)
	if !ok || progress.Stage != "rendering" || progress.Current != 1 || progress.Total != 4 {
		t.Fatalf("ReadProgressFile() = %+v, ok=%v", progress, ok)
	}
}
