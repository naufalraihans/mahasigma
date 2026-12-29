package pdftools

import (
	"encoding/json"
	"os"
	"strings"
	"unicode/utf8"
)

const (
	maxProgressFileBytes = 16 << 10
	maxProgressStage     = 64
	maxProgressMessage   = 500
	maxProgressCounter   = 1_000_000_000
)

// Progress is the sanitized progress payload written by the Python tool via
// --progress-file. Fields are advisory only; correctness never depends on it.
type Progress struct {
	Stage   string `json:"stage"`
	Current int    `json:"current"`
	Total   int    `json:"total"`
	Message string `json:"message"`
}

// ReadProgressFile reads and sanitizes a progress file. A missing, unreadable,
// oversized, symlinked, or invalid file is tolerated and reported as !ok.
func ReadProgressFile(path string) (Progress, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxProgressFileBytes {
		return Progress{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 || len(data) > maxProgressFileBytes {
		return Progress{}, false
	}
	return ParseProgress(data)
}

// ParseProgress decodes and clamps an untrusted progress JSON document.
// Control characters are stripped and text fields are truncated.
func ParseProgress(data []byte) (Progress, bool) {
	var raw Progress
	if err := json.Unmarshal(data, &raw); err != nil {
		return Progress{}, false
	}
	stage := SanitizeProgressText(raw.Stage, maxProgressStage, "")
	if stage == "" {
		return Progress{}, false
	}
	current := clampCounter(raw.Current)
	total := clampCounter(raw.Total)
	if total > 0 && current > total {
		current = total
	}
	return Progress{
		Stage:   stage,
		Current: current,
		Total:   total,
		Message: SanitizeProgressText(raw.Message, maxProgressMessage, ""),
	}, true
}

func clampCounter(value int) int {
	if value < 0 {
		return 0
	}
	if value > maxProgressCounter {
		return maxProgressCounter
	}
	return value
}

// SanitizeProgressText strips control characters, collapses whitespace,
// redacts the optional secret, and truncates to maxRunes runes.
func SanitizeProgressText(value string, maxRunes int, secret string) string {
	value = strings.ToValidUTF8(value, "")
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, value)
	value = strings.Join(strings.Fields(value), " ")
	if secret != "" {
		value = strings.ReplaceAll(value, secret, "[REDACTED]")
	}
	return truncateRunes(value, maxRunes)
}

func truncateRunes(value string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	return string([]rune(value)[:maxRunes])
}
