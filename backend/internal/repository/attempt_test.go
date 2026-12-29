package repository

import (
	"testing"

	"mahasigma/backend/internal/entity"
)

func TestSanitizeQuestionSnapshotHTML(t *testing.T) {
	explanation := `<p onmouseover="bad()">Penjelasan<script>bad()</script></p>`
	got := sanitizeQuestionSnapshotHTML(entity.QuestionSnapshot{
		Stem:        `<h2 onclick="bad()">Soal<script>bad()</script></h2>`,
		Explanation: &explanation,
		Options: []entity.AttemptOptionSnapshot{{
			ID: 8, Label: "A", Content: `<p>Opsi<img src="javascript:bad()" onerror="bad()"></p>`, IsCorrect: true, OrderIndex: 2,
		}},
	})
	if got.Stem != "<h2>Soal</h2>" || got.Explanation == nil || *got.Explanation != "<p>Penjelasan</p>" || got.Options[0].Content != "<p>Opsi</p>" {
		t.Fatalf("snapshot HTML not sanitized: %+v", got)
	}
	if got.Options[0].ID != 8 || got.Options[0].Label != "A" || !got.Options[0].IsCorrect || got.Options[0].OrderIndex != 2 {
		t.Fatalf("sanitization changed option semantics: %+v", got.Options[0])
	}
}
