package pdftools

import (
	"encoding/json"
	"os"
	"path/filepath"
)

const (
	maxReviewFileBytes = 8 << 20
	maxSummaryModelLen = 120
)

// ReadResultSummary reads <bundleDir>/review.json (when present and regular)
// and returns a JSON object containing only whitelisted aggregate metadata.
// Missing, oversized, symlinked, or invalid files yield nil; summary failures
// never fail a job.
func ReadResultSummary(bundleDir string) []byte {
	path := filepath.Join(bundleDir, "review.json")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxReviewFileBytes {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) > maxReviewFileBytes {
		return nil
	}
	return SummarizeReview(data)
}

// SummarizeReview extracts aggregate counts and non-content metadata from the
// tool's review.json. Question text, options, warnings, provider credentials,
// URLs, diagnostics messages, and any unknown fields are never copied.
func SummarizeReview(data []byte) []byte {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil
	}
	summary := make(map[string]any)

	if mode := decodeJSONString(raw["mode"]); safeSummaryToken(mode) {
		summary["mode"] = mode
	}
	if count, ok := decodeJSONInt(raw["page_count"]); ok && count >= 0 {
		summary["page_count"] = count
	}
	if questions := decodeJSONArray(raw["questions"]); questions != nil {
		summary["questions_total"] = len(questions)
		byStatus := make(map[string]int)
		figures := 0
		for _, item := range questions {
			var question map[string]json.RawMessage
			if json.Unmarshal(item, &question) != nil {
				continue
			}
			if status := decodeJSONString(question["status"]); safeSummaryToken(status) {
				byStatus[status]++
			}
			if associations := decodeJSONArray(question["image_associations"]); associations != nil {
				figures += len(associations)
			}
		}
		if len(byStatus) > 0 {
			summary["questions_by_status"] = byStatus
		}
		if figures > 0 {
			summary["figures"] = figures
		}
	}
	for _, field := range []struct {
		source string
		target string
	}{
		{source: "dropped_questions", target: "dropped_questions"},
		{source: "failed_chunks", target: "failed_chunks"},
		{source: "unassigned_figures", target: "unassigned_figures"},
		{source: "diagnostics", target: "diagnostics"},
		{source: "page_previews", target: "previews"},
	} {
		if items := decodeJSONArray(raw[field.source]); items != nil {
			summary[field.target] = len(items)
		}
	}
	if visionRaw, ok := raw["vision"]; ok {
		var vision map[string]json.RawMessage
		if json.Unmarshal(visionRaw, &vision) == nil {
			for _, key := range []string{"chunks_total", "chunks_succeeded", "chunks_failed"} {
				if count, valid := decodeJSONInt(vision[key]); valid && count >= 0 {
					summary[key] = count
				}
			}
		}
	}
	if providerRaw, ok := raw["provider"]; ok {
		var provider map[string]json.RawMessage
		if json.Unmarshal(providerRaw, &provider) == nil {
			if model := SanitizeProgressText(decodeJSONString(provider["model"]), maxSummaryModelLen, ""); model != "" {
				summary["model"] = model
			}
		}
	}
	if len(summary) == 0 {
		return nil
	}
	encoded, err := json.Marshal(summary)
	if err != nil {
		return nil
	}
	return encoded
}

func decodeJSONString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		return ""
	}
	return value
}

func decodeJSONInt(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, false
	}
	return value, true
}

func decodeJSONArray(raw json.RawMessage) []json.RawMessage {
	if len(raw) == 0 {
		return nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil || items == nil {
		return nil
	}
	return items
}

func safeSummaryToken(value string) bool {
	if value == "" || len(value) > 32 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}
