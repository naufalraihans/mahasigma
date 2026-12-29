package repository

import (
	"testing"

	"mahasigma/backend/internal/entity"
)

func TestSanitizeQuestionHTMLFieldsCleansMergedLegacyContent(t *testing.T) {
	explanation := `<p onmouseover="bad()">Penjelasan<script>bad()</script></p>`
	current := entity.Question{
		Stem: `<h2 onclick="bad()">Soal<strong>tebal</strong><script>bad()</script></h2>`, Explanation: &explanation,
		Options: []entity.QuestionOption{{ID: 8, Label: "A", Content: `<p>Opsi<img src="javascript:bad()" onerror="bad()"></p>`, IsCorrect: true}},
	}
	got := sanitizeQuestionHTMLFields(current)
	if got.Stem != `<h2>Soal<strong>tebal</strong></h2>` || got.Explanation == nil || *got.Explanation != "<p>Penjelasan</p>" || got.Options[0].Content != "<p>Opsi</p>" {
		t.Fatalf("merged question HTML not sanitized: %+v", got)
	}
	if got.Options[0].ID != 8 || got.Options[0].Label != "A" || !got.Options[0].IsCorrect {
		t.Fatalf("sanitization changed option semantics: %+v", got.Options[0])
	}
	if current.Options[0].Content != `<p>Opsi<img src="javascript:bad()" onerror="bad()"></p>` {
		t.Fatalf("sanitization mutated source options: %+v", current.Options)
	}
	if questionOptionsEqual(current.Options, got.Options) {
		t.Fatal("sanitized legacy option must be detected as changed for persistence")
	}
}
