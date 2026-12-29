package pdftools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSummarizeReviewKeepsOnlyAggregates(t *testing.T) {
	review := map[string]any{
		"format":      "mahasigma-pdf-question-staging",
		"version":     1,
		"source_file": "rahasia-soal.pdf",
		"mode":        "vision-llm",
		"page_count":  7,
		"processing":  "SENSITIVE-PROCESSING-TEXT",
		"provider":    map[string]any{"base_url": "https://vision.example.test/v1", "model": "provider/model-vision", "api_key": "LEAK-ME-NOT"},
		"vision":      map[string]any{"chunks_total": 4, "chunks_succeeded": 3, "chunks_failed": 1, "usage": map[string]any{"total_tokens": 999}},
		"page_previews": []any{
			map[string]any{"page": 1, "file": "assets/page-0001.png", "bytes": 10},
			map[string]any{"page": 2, "file": "assets/page-0002.png", "bytes": 20},
		},
		"questions": []any{
			map[string]any{
				"key": "vision-p01-q1-0001", "status": "draft", "stem": "SENSITIVE-QUESTION-STEM",
				"options":            []any{"A", "B"},
				"answer_key":         nil,
				"image_associations": []any{map[string]any{"file": "assets/figure-1.png"}},
				"diagnostics":        []any{"SENSITIVE-WARNING"},
			},
			map[string]any{"key": "vision-p02-q2-0002", "status": "draft", "stem": "SENSITIVE-QUESTION-2"},
			map[string]any{"key": "vision-p03-q3-0003"},
		},
		"dropped_questions": []any{map[string]any{"reason": "SENSITIVE-DROP"}},
		"failed_chunks":     []any{map[string]any{"error": "SENSITIVE-ERROR"}},
		"unassigned_figures": []any{
			map[string]any{"file": "x.png"}, map[string]any{"file": "y.png"}, map[string]any{"file": "z.png"},
		},
		"diagnostics": []any{map[string]any{"message": "SENSITIVE-DIAGNOSTIC"}},
		"unknown":     map[string]any{"raw": "LEAK-ME-NOT-EITHER"},
	}
	payload, err := json.Marshal(review)
	if err != nil {
		t.Fatal(err)
	}
	summaryBytes := SummarizeReview(payload)
	if len(summaryBytes) == 0 {
		t.Fatal("SummarizeReview() returned nil for valid review")
	}
	encoded := string(summaryBytes)
	for _, forbidden := range []string{"SENSITIVE", "LEAK-ME", "rahasia-soal.pdf", "vision.example.test", "figure-1.png", "page-0001.png"} {
		if strings.Contains(encoded, forbidden) {
			t.Fatalf("result summary leaked %q: %s", forbidden, encoded)
		}
	}

	var summary map[string]any
	if err := json.Unmarshal(summaryBytes, &summary); err != nil {
		t.Fatalf("summary is not valid JSON: %v", err)
	}
	assertNumber := func(key string, want float64) {
		t.Helper()
		if got, ok := summary[key].(float64); !ok || got != want {
			t.Errorf("summary[%q] = %v, want %v (full: %s)", key, summary[key], want, encoded)
		}
	}
	if summary["mode"] != "vision-llm" || summary["model"] != "provider/model-vision" {
		t.Errorf("summary metadata = %v", summary)
	}
	assertNumber("page_count", 7)
	assertNumber("questions_total", 3)
	assertNumber("figures", 1)
	assertNumber("dropped_questions", 1)
	assertNumber("failed_chunks", 1)
	assertNumber("unassigned_figures", 3)
	assertNumber("diagnostics", 1)
	assertNumber("previews", 2)
	assertNumber("chunks_total", 4)
	assertNumber("chunks_succeeded", 3)
	assertNumber("chunks_failed", 1)
	byStatus, ok := summary["questions_by_status"].(map[string]any)
	if !ok || byStatus["draft"] != float64(2) {
		t.Errorf("questions_by_status = %v, want draft=2", summary["questions_by_status"])
	}
}

func TestSummarizeReviewRejectsGarbage(t *testing.T) {
	for _, payload := range []string{"", "not json", "[]", "null", `{"unknown": 1}`, `{"mode": "bad mode!"}`} {
		if got := SummarizeReview([]byte(payload)); got != nil {
			t.Errorf("SummarizeReview(%q) = %s, want nil", payload, got)
		}
	}
	// Deterministic-mode review.json has no "status" fields; only aggregate
	// fields that exist are kept.
	deterministic := []byte(`{"mode":"local","questions":[{"key":"k","type":"single_choice","answer_key":null}]}`)
	got := SummarizeReview(deterministic)
	if !strings.Contains(string(got), `"questions_total":1`) || strings.Contains(string(got), "questions_by_status") {
		t.Fatalf("deterministic summary = %s", got)
	}
}

func TestReadResultSummaryToleratesMissingAndOversizedReview(t *testing.T) {
	dir := t.TempDir()
	if got := ReadResultSummary(dir); got != nil {
		t.Fatalf("missing review.json yielded %s", got)
	}
	bundle := filepath.Join(dir, "bundle")
	if err := os.MkdirAll(bundle, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bundle, "review.json"), []byte(`{"mode":"vision-llm","page_count":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	summary := ReadResultSummary(bundle)
	if !strings.Contains(string(summary), `"page_count":2`) {
		t.Fatalf("ReadResultSummary() = %s", summary)
	}
	if err := os.WriteFile(filepath.Join(bundle, "review.json"), []byte(`{"mode":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ReadResultSummary(bundle); got != nil {
		t.Fatalf("invalid review.json yielded %s", got)
	}
}
