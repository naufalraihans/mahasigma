package handler

import (
	"testing"

	"mahasigma/backend/internal/entity"
)

func TestQuestionAdminResponseSanitizesLegacyHTML(t *testing.T) {
	explanation := `<p onmouseover="bad()">Penjelasan<script>bad()</script></p>`
	got := questionAdminResponse(entity.Question{
		TryoutID: 9, OrderIndex: 2,
		Stem: `<p onclick="bad()">Soal<script>bad()</script></p>`, Explanation: &explanation,
		Options: []entity.QuestionOption{{ID: 8, Label: "A", Content: `<strong onmouseover="bad()">Opsi</strong><iframe src="https://evil.test"></iframe>`, IsCorrect: true}},
	})
	if got.Stem != "<p>Soal</p>" || got.Explanation == nil || *got.Explanation != "<p>Penjelasan</p>" || got.Options[0].Content != "<strong>Opsi</strong>" {
		t.Fatalf("unsafe legacy admin response: %+v", got)
	}
	if got.Options[0].Id != 8 || !got.Options[0].IsCorrect {
		t.Fatalf("option identity/correctness changed: %+v", got.Options)
	}
	if got.TryoutId != 9 || got.OrderIndex != 2 {
		t.Fatalf("question ownership fields changed: %+v", got)
	}
}

func TestAttemptResponsesSanitizeLegacySnapshotHTML(t *testing.T) {
	explanation := `<p onclick="bad()">Penjelasan<script>bad()</script></p>`
	attempt := entity.TryoutAttempt{Status: "in_progress", Questions: []entity.QuestionSnapshot{{
		QuestionID: 7, Type: "single_choice", Stem: `<p onclick="bad()">Soal<script>bad()</script></p>`, Explanation: &explanation,
		Options: []entity.AttemptOptionSnapshot{{ID: 8, Label: "A", Content: `<strong onclick="bad()">Opsi</strong><iframe src="https://evil.test"></iframe>`, IsCorrect: true}},
	}}}
	active := attemptObjectResponse(attempt)
	if active.Questions[0].Stem != "<p>Soal</p>" || active.Questions[0].Options == nil || (*active.Questions[0].Options)[0].Content != "<strong>Opsi</strong>" {
		t.Fatalf("unsafe active legacy snapshot response: %+v", active.Questions)
	}
	attempt.Status = "submitted"
	review := attemptReviewResponse(attempt)
	item := review.Items[0]
	if item.Stem != "<p>Soal</p>" || item.Explanation == nil || *item.Explanation != "<p>Penjelasan</p>" || item.Options[0].Content != "<strong>Opsi</strong>" {
		t.Fatalf("unsafe legacy review snapshot response: %+v", item)
	}
	if item.Options[0].Id != 8 || !item.Options[0].IsCorrect || len(item.CorrectAnswer) != 1 || item.CorrectAnswer[0] != "A" {
		t.Fatalf("review answer semantics changed: %+v", item)
	}
}
