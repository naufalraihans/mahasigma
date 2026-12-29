package usecase

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

type questionHTMLRepository struct {
	TryoutEngineRepository
	create func(entity.Question) (entity.Question, error)
	update func(entity.QuestionUpdate, func(entity.Question) bool) (entity.Question, error)
	get    entity.Question
}

func (r *questionHTMLRepository) CreateQuestion(_ context.Context, item entity.Question) (entity.Question, error) {
	return r.create(item)
}

func (r *questionHTMLRepository) UpdateQuestion(_ context.Context, _ int64, update entity.QuestionUpdate, validate func(entity.Question) bool) (entity.Question, error) {
	return r.update(update, validate)
}

func (r *questionHTMLRepository) GetQuestion(context.Context, int64) (entity.Question, error) {
	return r.get, nil
}

func unsafeHTMLQuestion() entity.Question {
	explanation := `<p onclick="bad()">Penjelasan<script>bad()</script></p>`
	return entity.Question{ID: 7, TryoutID: 42, Subtest: "PU", Type: "single_choice",
		Stem: `<p>Soal<img src="javascript:bad()" onerror="bad()"><script>bad()</script></p>`, Explanation: &explanation,
		Options: []entity.QuestionOption{
			{ID: 11, Label: "A", Content: `<strong onclick="bad()">A</strong>`, IsCorrect: true, OrderIndex: 0},
			{ID: 12, Label: "B", Content: `<p>B<iframe src="https://evil.test"></iframe></p>`, OrderIndex: 1},
		},
	}
}

func assertQuestionHTMLClean(t *testing.T, item entity.Question) {
	t.Helper()
	if item.Stem != "<p>Soal</p>" || item.Explanation == nil || *item.Explanation != "<p>Penjelasan</p>" {
		t.Fatalf("question HTML not sanitized: stem=%q explanation=%v", item.Stem, item.Explanation)
	}
	if len(item.Options) != 2 || item.Options[0].Content != "<strong>A</strong>" || item.Options[1].Content != "<p>B</p>" {
		t.Fatalf("question options not sanitized: %+v", item.Options)
	}
	if item.Options[0].ID != 11 || item.Options[1].ID != 12 || !item.Options[0].IsCorrect || item.Options[1].IsCorrect {
		t.Fatalf("question HTML sanitization changed option identity or correctness: %+v", item.Options)
	}
}

func TestCreateQuestionSanitizesAllHTMLBeforeRepositoryWrite(t *testing.T) {
	r := &questionHTMLRepository{create: func(item entity.Question) (entity.Question, error) {
		if item.Status != "ready" {
			t.Fatalf("omitted create status = %q, want ready", item.Status)
		}
		assertQuestionHTMLClean(t, item)
		return item, nil
	}}
	got, err := NewTryoutEngine(r, nil).CreateQuestion(context.Background(), unsafeHTMLQuestion())
	if err != nil {
		t.Fatal(err)
	}
	assertQuestionHTMLClean(t, got)
}

func TestDraftQuestionCanOmitAnswerButReadyQuestionCannot(t *testing.T) {
	draft := entity.Question{Subtest: "PU", Type: "true_false", Status: "draft", Stem: "Pernyataan"}
	if !validQuestionForStatus(draft) {
		t.Fatal("valid true_false draft without key was rejected")
	}
	ready := draft
	ready.Status = "ready"
	if validQuestionForStatus(ready) {
		t.Fatal("ready true_false without key was accepted")
	}
	answer := "true"
	ready.ShortAnswer = &answer
	if !validQuestionForStatus(ready) {
		t.Fatal("ready true_false with explicit key was rejected")
	}
}

func TestDraftQuestionStillValidatesTypeAndSuppliedOptionContent(t *testing.T) {
	item := entity.Question{Subtest: "PU", Type: "single_choice", Status: "draft", Stem: "Pilih"}
	if !validQuestionForStatus(item) {
		t.Fatal("choice draft without options was rejected")
	}
	item.Options = []entity.QuestionOption{
		{Label: "A", Content: "Opsi A", IsCorrect: true, OrderIndex: 0},
		{Label: "B", Content: "Opsi B", IsCorrect: true, OrderIndex: 1},
	}
	if validQuestionForStatus(item) {
		t.Fatal("single-choice draft with conflicting keys was accepted")
	}
	item.Options[1].IsCorrect = false
	if !validQuestionForStatus(item) {
		t.Fatal("structurally valid incomplete choice draft was rejected")
	}
	item.Options[1].Content = "  "
	if validQuestionForStatus(item) {
		t.Fatal("blank supplied option content was accepted in a draft")
	}
}

func TestCreateQuestionRejectsStemOrOptionEmptiedBySanitizer(t *testing.T) {
	for _, field := range []string{"stem", "option"} {
		t.Run(field, func(t *testing.T) {
			item := unsafeHTMLQuestion()
			if field == "stem" {
				item.Stem = "<script>bad()</script>"
			} else {
				item.Options[0].Content = "<script>bad()</script>"
			}
			r := &questionHTMLRepository{create: func(entity.Question) (entity.Question, error) {
				t.Fatal("unsafe empty content reached repository")
				return entity.Question{}, nil
			}}
			if _, err := NewTryoutEngine(r, nil).CreateQuestion(context.Background(), item); !errors.Is(err, ErrInvalidTryoutEngineInput) {
				t.Fatalf("got error %v, want invalid input", err)
			}
		})
	}
}

func TestUpdateQuestionSanitizesAllSuppliedHTMLBeforeRepositoryWrite(t *testing.T) {
	item := unsafeHTMLQuestion()
	r := &questionHTMLRepository{update: func(update entity.QuestionUpdate, validate func(entity.Question) bool) (entity.Question, error) {
		merged := item
		merged.Stem, merged.Explanation, merged.Options = update.Stem, update.Explanation, update.Options
		assertQuestionHTMLClean(t, merged)
		if !validate(merged) {
			t.Fatal("valid sanitized question rejected")
		}
		return merged, nil
	}}
	got, err := NewTryoutEngine(r, nil).UpdateQuestion(context.Background(), item.ID, entity.QuestionUpdate{
		StemSet: true, Stem: item.Stem, ExplanationSet: true, Explanation: item.Explanation, OptionsSet: true, Options: item.Options,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertQuestionHTMLClean(t, got)
}

func TestUpdateQuestionPreservesNullableAndOmittedFields(t *testing.T) {
	for _, update := range []entity.QuestionUpdate{{ExplanationSet: true}, {ShortAnswerSet: true}} {
		r := &questionHTMLRepository{update: func(got entity.QuestionUpdate, _ func(entity.Question) bool) (entity.Question, error) {
			if !reflect.DeepEqual(got, update) {
				t.Fatalf("update presence changed: got %+v want %+v", got, update)
			}
			return entity.Question{}, nil
		}}
		if _, err := NewTryoutEngine(r, nil).UpdateQuestion(context.Background(), 7, update); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpdateQuestionValidatesSanitizedContent(t *testing.T) {
	r := &questionHTMLRepository{update: func(update entity.QuestionUpdate, validate func(entity.Question) bool) (entity.Question, error) {
		item := unsafeHTMLQuestion()
		item.Stem = update.Stem
		if validate(item) {
			t.Fatal("question emptied by sanitizer was accepted")
		}
		return entity.Question{}, repository.ErrTryoutEngineInvalid
	}}
	_, err := NewTryoutEngine(r, nil).UpdateQuestion(context.Background(), 7, entity.QuestionUpdate{StemSet: true, Stem: "<script>bad()</script>"})
	if !errors.Is(err, repository.ErrTryoutEngineInvalid) {
		t.Fatalf("got error %v, want repository validation error", err)
	}
}

func TestCreateQuestionRequiresTryoutOwnership(t *testing.T) {
	item := unsafeHTMLQuestion()
	item.TryoutID = 0
	r := &questionHTMLRepository{create: func(entity.Question) (entity.Question, error) {
		t.Fatal("question without tryout reached repository")
		return entity.Question{}, nil
	}}
	if _, err := NewTryoutEngine(r, nil).CreateQuestion(context.Background(), item); !errors.Is(err, ErrInvalidTryoutEngineInput) {
		t.Fatalf("got error %v, want invalid input", err)
	}
}

func TestListQuestionsRequiresTryoutFilter(t *testing.T) {
	r := &questionHTMLRepository{}
	if _, err := NewTryoutEngine(r, nil).ListQuestions(context.Background(), entity.QuestionFilter{}, 1, 20); !errors.Is(err, ErrInvalidTryoutEngineInput) {
		t.Fatalf("got error %v, want invalid input", err)
	}
}

func TestReorderTryoutQuestionsValidatesIDsBeforeRepository(t *testing.T) {
	r := &questionHTMLRepository{}
	service := NewTryoutEngine(r, nil)
	if _, err := service.ReorderTryoutQuestions(context.Background(), 1, []int64{2, 2}); !errors.Is(err, ErrInvalidTryoutEngineInput) {
		t.Fatalf("duplicate reorder ids: got %v, want invalid input", err)
	}
	if _, err := service.ReorderTryoutQuestions(context.Background(), 1, []int64{0}); !errors.Is(err, ErrInvalidTryoutEngineInput) {
		t.Fatalf("non-positive reorder id: got %v, want invalid input", err)
	}
	if _, err := service.ReorderTryoutQuestions(context.Background(), 0, nil); !errors.Is(err, repository.ErrTryoutEngineNotFound) {
		t.Fatalf("non-positive tryout id: got %v, want not found", err)
	}
}

func TestGetQuestionSanitizesLegacyHTML(t *testing.T) {
	r := &questionHTMLRepository{get: unsafeHTMLQuestion()}
	got, err := NewTryoutEngine(r, nil).GetQuestion(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	assertQuestionHTMLClean(t, got)
}
