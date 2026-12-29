package usecase

import (
	"context"
	"math"
	"sort"
	"strings"
	"unicode"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
)

func (s *TryoutEngine) ListUserAttempts(ctx context.Context, userID int64, filter entity.AttemptFilter, page, perPage int) (entity.AttemptPage, error) {
	limit, offset, err := tryoutEnginePagination(page, perPage)
	if err != nil {
		return entity.AttemptPage{}, err
	}
	if filter.Status != "" && !validAttemptStatus(filter.Status) || filter.TryoutID != nil && *filter.TryoutID <= 0 {
		return entity.AttemptPage{}, ErrInvalidTryoutEngineInput
	}
	if err := s.expireUserAttempts(ctx, userID); err != nil {
		return entity.AttemptPage{}, err
	}
	total, err := s.repository.CountUserAttempts(ctx, userID, filter)
	if err != nil {
		return entity.AttemptPage{}, err
	}
	items, err := s.repository.ListUserAttempts(ctx, userID, filter, limit, offset)
	if err != nil {
		return entity.AttemptPage{}, err
	}
	for index := range items {
		if items[index].Status == "in_progress" {
			items[index], err = s.repository.GetAttempt(ctx, userID, items[index].ID, s.scoreAttempt)
			if err != nil {
				return entity.AttemptPage{}, err
			}
		}
	}
	return entity.AttemptPage{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: tryoutEngineTotalPages(total, perPage)}, nil
}

func (s *TryoutEngine) StartAttempt(ctx context.Context, userID int64, slug string) (entity.TryoutAttempt, bool, error) {
	return s.repository.StartAttempt(ctx, userID, slug, s.weights, s.scoreAttempt)
}

func (s *TryoutEngine) GetAttempt(ctx context.Context, userID, attemptID int64) (entity.TryoutAttempt, error) {
	return s.repository.GetAttempt(ctx, userID, attemptID, s.scoreAttempt)
}

func (s *TryoutEngine) SaveAnswer(ctx context.Context, userID, attemptID, questionID int64, answer []string) (entity.AnswerSaveResult, error) {
	if len(answer) > 10 {
		return entity.AnswerSaveResult{}, ErrInvalidTryoutEngineInput
	}
	for _, value := range answer {
		if len(value) > 200 {
			return entity.AnswerSaveResult{}, ErrInvalidTryoutEngineInput
		}
	}
	return s.repository.SaveAnswer(ctx, userID, attemptID, questionID, answer, validateAttemptAnswer, s.scoreAttempt)
}

func (s *TryoutEngine) SubmitAttempt(ctx context.Context, userID, attemptID int64) (entity.TryoutAttempt, error) {
	return s.repository.SubmitAttempt(ctx, userID, attemptID, s.scoreAttempt)
}

func (s *TryoutEngine) FinishSubtest(ctx context.Context, userID, attemptID int64) (entity.TryoutAttempt, error) {
	return s.repository.FinishSubtest(ctx, userID, attemptID, s.scoreAttempt)
}

func (s *TryoutEngine) StartSubtest(ctx context.Context, userID, attemptID int64) (entity.TryoutAttempt, error) {
	return s.repository.StartSubtest(ctx, userID, attemptID, s.scoreAttempt)
}

func (s *TryoutEngine) expireUserAttempts(ctx context.Context, userID int64) error {
	expirer, ok := s.repository.(interface {
		ExpireUserAttempts(context.Context, int64, repository.AttemptScorer) error
	})
	if !ok {
		return nil
	}
	return expirer.ExpireUserAttempts(ctx, userID, s.scoreAttempt)
}

func (s *TryoutEngine) scoreAttempt(questions []entity.QuestionSnapshot, answers []entity.AttemptAnswer) entity.AttemptScore {
	byQuestion := make(map[int64][]string, len(answers))
	for _, answer := range answers {
		byQuestion[answer.QuestionID] = answer.Answer
	}
	type subtestScore struct {
		Correct int
		Total   int
		Weight  float64
	}
	groups := make(map[string]subtestScore)
	correctByID := make(map[int64]bool, len(questions))
	correctCount := 0
	for _, question := range questions {
		group := groups[question.Subtest]
		group.Total++
		group.Weight = question.Weight
		correct := answerMatchesSnapshot(question, byQuestion[question.QuestionID])
		correctByID[question.QuestionID] = correct
		if correct {
			group.Correct++
			correctCount++
		}
		groups[question.Subtest] = group
	}
	subtests := make([]string, 0, len(groups))
	for subtest := range groups {
		subtests = append(subtests, subtest)
	}
	sort.Strings(subtests)
	breakdown := make(map[string]any, len(groups)+1)
	weightedTotal, weightTotal := 0.0, 0.0
	for _, subtest := range subtests {
		group := groups[subtest]
		rawScore := 100 * float64(group.Correct) / float64(group.Total)
		breakdown[subtest] = map[string]any{
			"score": round2(rawScore), "correct": group.Correct, "total": group.Total, "weight": group.Weight,
		}
		weightedTotal += rawScore * group.Weight
		weightTotal += group.Weight
	}
	totalScore := 0.0
	if weightTotal > 0 {
		totalScore = round2(weightedTotal / weightTotal)
	}
	breakdown["_total"] = totalScore
	return entity.AttemptScore{
		Score: totalScore, CorrectCount: correctCount, TotalQuestions: len(questions),
		Breakdown: breakdown, Answers: correctByID,
	}
}

func validateAttemptAnswer(answer []string, question entity.QuestionSnapshot) error {
	if !validateAnswerForSnapshot(answer, question) {
		return ErrInvalidTryoutEngineInput
	}
	return nil
}

func answerMatchesSnapshot(question entity.QuestionSnapshot, answer []string) bool {
	switch question.Type {
	case "single_choice":
		if len(answer) != 1 {
			return false
		}
		correct := correctLabels(question.Options)
		return len(correct) == 1 && answer[0] == correct[0]
	case "multi_choice":
		if len(answer) == 0 || hasDuplicateStrings(answer) {
			return false
		}
		return equalStringSets(answer, correctLabels(question.Options))
	case "true_false":
		return len(answer) == 1 && (answer[0] == "true" || answer[0] == "false") && answer[0] == strings.ToLower(strings.TrimSpace(valueOrEmpty(question.ShortAnswer)))
	case "short_text":
		return len(answer) == 1 && normalizeShortText(answer[0]) == normalizeShortText(valueOrEmpty(question.ShortAnswer))
	default:
		return false
	}
}

func correctLabels(options []entity.AttemptOptionSnapshot) []string {
	labels := make([]string, 0)
	for _, option := range options {
		if option.IsCorrect {
			labels = append(labels, option.Label)
		}
	}
	return labels
}

func validateAnswerForSnapshot(answer []string, question entity.QuestionSnapshot) bool {
	switch question.Type {
	case "single_choice":
		return len(answer) == 1 && optionLabelExists(question.Options, answer[0])
	case "multi_choice":
		if len(answer) == 0 {
			return true
		}
		if hasDuplicateStrings(answer) {
			return false
		}
		for _, label := range answer {
			if !optionLabelExists(question.Options, label) {
				return false
			}
		}
		return true
	case "true_false":
		return len(answer) == 1 && (answer[0] == "true" || answer[0] == "false")
	case "short_text":
		return len(answer) == 1
	default:
		return false
	}
}

func normalizeShortText(value string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(strings.TrimSpace(value)), unicode.IsSpace), " ")
}

func hasDuplicateStrings(values []string) bool {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			return true
		}
		seen[value] = struct{}{}
	}
	return false
}

func equalStringSets(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	seen := make(map[string]struct{}, len(left))
	for _, value := range left {
		seen[value] = struct{}{}
	}
	for _, value := range right {
		if _, ok := seen[value]; !ok {
			return false
		}
	}
	return true
}

func optionLabelExists(options []entity.AttemptOptionSnapshot, label string) bool {
	for _, option := range options {
		if option.Label == label {
			return true
		}
	}
	return false
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func round2(value float64) float64 { return math.Round(value*100) / 100 }
