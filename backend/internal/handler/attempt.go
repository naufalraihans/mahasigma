package handler

import (
	"context"
	"errors"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"
	"mahasigma/backend/internal/sanitize"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func (h *TryoutEngineHandler) ListUserAttempts(ctx context.Context, request api.ListUserAttemptsRequestObject) (api.ListUserAttemptsResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.ListUserAttempts401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	filter := entity.AttemptFilter{}
	if request.Params.TryoutId != nil {
		filter.TryoutID = request.Params.TryoutId
	}
	if request.Params.Status != nil {
		filter.Status = string(*request.Params.Status)
	}
	result, err := h.service.ListUserAttempts(ctx, user.ID, filter, page, perPage)
	if errors.Is(err, usecase.ErrInvalidTryoutEnginePage) || errors.Is(err, usecase.ErrInvalidTryoutEngineInput) {
		return api.ListUserAttempts422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("query", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.ListUserAttempts500JSONResponse]("list user attempts failed"), nil
	}
	data := make([]api.AttemptSummary, 0, len(result.Items))
	for _, item := range result.Items {
		data = append(data, attemptSummaryResponse(item))
	}
	return api.ListUserAttempts200JSONResponse(api.AttemptSummaryPage{Data: data, Meta: pageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *TryoutEngineHandler) StartAttempt(ctx context.Context, request api.StartAttemptRequestObject) (api.StartAttemptResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.StartAttempt401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, created, err := h.service.StartAttempt(ctx, user.ID, request.Slug)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.StartAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutEngineNoAccess) {
		return api.StartAttempt403JSONResponse{ForbiddenJSONResponse: api.ForbiddenJSONResponse(errorResponse("PAKET_DIPERLUKAN", "Paket aktif diperlukan untuk memulai tryout ini"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutNoQuestions) {
		return api.StartAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout belum memiliki soal"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutNoSubtests) {
		return api.StartAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout belum memiliki subtest"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestEmpty) {
		return api.StartAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout memiliki subtest tanpa soal"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestMismatch) {
		return api.StartAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout memiliki soal di luar subtest terdaftar"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutIncompleteQuestions) {
		return api.StartAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout memiliki soal yang belum siap"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.StartAttempt500JSONResponse]("start attempt failed"), nil
	}
	response := attemptObjectResponse(item)
	if created {
		return api.StartAttempt201JSONResponse(response), nil
	}
	return api.StartAttempt200JSONResponse(response), nil
}

func (h *TryoutEngineHandler) GetAttempt(ctx context.Context, request api.GetAttemptRequestObject) (api.GetAttemptResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetAttempt401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.GetAttempt(ctx, user.ID, int64(request.AttemptId))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.GetAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt tidak ditemukan"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.GetAttempt500JSONResponse]("get attempt failed"), nil
	}
	return api.GetAttempt200JSONResponse(attemptObjectResponse(item)), nil
}

func (h *TryoutEngineHandler) SaveAttemptAnswer(ctx context.Context, request api.SaveAttemptAnswerRequestObject) (api.SaveAttemptAnswerResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.SaveAttemptAnswer401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if request.Body == nil {
		return tryoutEngineValidation[api.SaveAttemptAnswer422JSONResponse]("answer wajib diisi"), nil
	}
	saved, err := h.service.SaveAnswer(ctx, user.ID, int64(request.AttemptId), int64(request.QuestionId), request.Body.Answer)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.SaveAttemptAnswer404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt atau soal tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrAttemptExpired) {
		return api.SaveAttemptAnswer409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("ATTEMPT_EXPIRED", "Waktu attempt sudah habis"))}, nil
	}
	if errors.Is(err, repository.ErrAttemptFinal) {
		return api.SaveAttemptAnswer409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("ATTEMPT_FINAL", "Attempt sudah selesai"))}, nil
	}
	if errors.Is(err, repository.ErrSubtestExpired) {
		return api.SaveAttemptAnswer409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("SUBTEST_EXPIRED", "Waktu subtest aktif sudah habis; mulai subtest berikutnya"))}, nil
	}
	if errors.Is(err, repository.ErrNoActiveSubtest) {
		return api.SaveAttemptAnswer409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("NO_ACTIVE_SUBTEST", "Tidak ada subtest aktif; mulai subtest berikutnya terlebih dahulu"))}, nil
	}
	if errors.Is(err, repository.ErrQuestionNotInActiveSubtest) {
		return api.SaveAttemptAnswer409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("QUESTION_NOT_IN_ACTIVE_SUBTEST", "Soal bukan bagian dari subtest aktif"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) {
		return tryoutEngineValidation[api.SaveAttemptAnswer422JSONResponse]("Bentuk jawaban tidak sesuai dengan tipe soal"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.SaveAttemptAnswer500JSONResponse]("save attempt answer failed"), nil
	}
	return api.SaveAttemptAnswer200JSONResponse(api.AnswerSaved{
		QuestionId: saved.QuestionID, AnsweredAt: timezone.InGMT7(saved.AnsweredAt), UpdatedAt: timezone.InGMT7(saved.UpdatedAt),
		ServerTime: timezone.InGMT7(saved.ServerTime), ExpiresAt: timePointerGMT7(saved.ExpiresAt), Status: api.AttemptStatus(saved.Status),
		CurrentSubtest: saved.CurrentSubtest, SubtestExpiresAt: timePointerGMT7(saved.SubtestExpiresAt),
	}), nil
}

func (h *TryoutEngineHandler) SubmitAttempt(ctx context.Context, request api.SubmitAttemptRequestObject) (api.SubmitAttemptResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.SubmitAttempt401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.SubmitAttempt(ctx, user.ID, int64(request.AttemptId))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.SubmitAttempt404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrAttemptIncomplete) {
		return api.SubmitAttempt409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("ATTEMPT_INCOMPLETE", "Masih ada subtest yang belum selesai"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.SubmitAttempt500JSONResponse]("submit attempt failed"), nil
	}
	return api.SubmitAttempt200JSONResponse(attemptResultResponse(item)), nil
}

func (h *TryoutEngineHandler) FinishAttemptSubtest(ctx context.Context, request api.FinishAttemptSubtestRequestObject) (api.FinishAttemptSubtestResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.FinishAttemptSubtest401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.FinishSubtest(ctx, user.ID, int64(request.AttemptId))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.FinishAttemptSubtest404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrSubtestNotSupported) {
		return api.FinishAttemptSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("SUBTEST_NOT_SUPPORTED", "Attempt ini tidak menggunakan subtest"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.FinishAttemptSubtest500JSONResponse]("finish attempt subtest failed"), nil
	}
	return api.FinishAttemptSubtest200JSONResponse(attemptObjectResponse(item)), nil
}

func (h *TryoutEngineHandler) StartAttemptSubtest(ctx context.Context, request api.StartAttemptSubtestRequestObject) (api.StartAttemptSubtestResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.StartAttemptSubtest401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.StartSubtest(ctx, user.ID, int64(request.AttemptId))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.StartAttemptSubtest404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrAttemptFinal) {
		return api.StartAttemptSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("ATTEMPT_FINAL", "Attempt sudah selesai"))}, nil
	}
	if errors.Is(err, repository.ErrSubtestNotSupported) {
		return api.StartAttemptSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("SUBTEST_NOT_SUPPORTED", "Attempt ini tidak menggunakan subtest"))}, nil
	}
	if errors.Is(err, repository.ErrNoActiveSubtest) {
		return api.StartAttemptSubtest409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("NO_ACTIVE_SUBTEST", "Subtest pending tidak dapat dimulai"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.StartAttemptSubtest500JSONResponse]("start attempt subtest failed"), nil
	}
	return api.StartAttemptSubtest200JSONResponse(attemptObjectResponse(item)), nil
}

func (h *TryoutEngineHandler) GetAttemptResult(ctx context.Context, request api.GetAttemptResultRequestObject) (api.GetAttemptResultResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetAttemptResult401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.GetAttempt(ctx, user.ID, int64(request.AttemptId))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.GetAttemptResult404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt tidak ditemukan"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.GetAttemptResult500JSONResponse]("get attempt result failed"), nil
	}
	if item.Status == "in_progress" {
		return api.GetAttemptResult409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("ATTEMPT_BELUM_SELESAI", "Attempt belum selesai"))}, nil
	}
	return api.GetAttemptResult200JSONResponse(attemptResultResponse(item)), nil
}

func (h *TryoutEngineHandler) GetAttemptReview(ctx context.Context, request api.GetAttemptReviewRequestObject) (api.GetAttemptReviewResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetAttemptReview401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.GetAttempt(ctx, user.ID, int64(request.AttemptId))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.GetAttemptReview404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Attempt tidak ditemukan"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.GetAttemptReview500JSONResponse]("get attempt review failed"), nil
	}
	if item.Status == "in_progress" {
		return api.GetAttemptReview409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("ATTEMPT_BELUM_SELESAI", "Attempt belum selesai"))}, nil
	}
	return api.GetAttemptReview200JSONResponse(attemptReviewResponse(item)), nil
}

func attemptSummaryResponse(item entity.TryoutAttempt) api.AttemptSummary {
	return api.AttemptSummary{Id: item.ID, TryoutId: item.TryoutID, TryoutSlug: item.TryoutSlug, TryoutTitle: item.TryoutTitle,
		Status: api.AttemptStatus(item.Status), Score: float32Pointer(item.Score), CorrectCount: item.CorrectCount,
		TotalQuestions: intPointer(item.TotalQuestions), StartedAt: timezone.InGMT7(item.StartedAt),
		SubmittedAt: timePointerGMT7(item.SubmittedAt)}
}

func attemptObjectResponse(item entity.TryoutAttempt) api.AttemptObject {
	questions := make([]api.AttemptQuestion, 0)
	answers := make([]api.AttemptAnswer, 0)
	if item.Status == "in_progress" {
		questions = make([]api.AttemptQuestion, 0, len(item.Questions))
		for _, question := range item.Questions {
			var options *[]api.AttemptOption
			if question.Type == "single_choice" || question.Type == "multi_choice" {
				mapped := make([]api.AttemptOption, 0, len(question.Options))
				for _, option := range question.Options {
					mapped = append(mapped, api.AttemptOption{Id: option.ID, Label: option.Label, Content: sanitize.QuestionHTML(option.Content)})
				}
				options = &mapped
			}
			questions = append(questions, api.AttemptQuestion{Id: question.QuestionID, Subtest: question.Subtest,
				Type: api.QuestionType(question.Type), OrderIndex: question.OrderIndex, Stem: sanitize.QuestionHTML(question.Stem), Options: options})
		}
		answers = make([]api.AttemptAnswer, 0, len(item.Answers))
		for _, answer := range item.Answers {
			answers = append(answers, api.AttemptAnswer{QuestionId: answer.QuestionID, Answer: answer.Answer})
		}
	}
	subtests := make([]api.AttemptSubtest, 0, len(item.Subtests))
	for _, subtest := range item.Subtests {
		subtests = append(subtests, api.AttemptSubtest{
			Subtest: subtest.Subtest, OrderIndex: subtest.OrderIndex, DurationMinutes: subtest.DurationMinutes,
			Status:    api.AttemptSubtestStatus(subtest.Status),
			StartedAt: timePointerGMT7(subtest.StartedAt), ExpiresAt: timePointerGMT7(subtest.ExpiresAt),
			EndedAt: timePointerGMT7(subtest.EndedAt), QuestionCount: subtest.QuestionCount,
		})
	}
	return api.AttemptObject{Id: item.ID, Tryout: api.TryoutRef{Id: item.TryoutID, Slug: item.TryoutSlug, Title: item.TryoutTitle},
		Status: api.AttemptStatus(item.Status), StartedAt: timezone.InGMT7(item.StartedAt), ExpiresAt: timePointerGMT7(item.ExpiresAt),
		ServerTime: timezone.InGMT7(item.ServerTime), DurationMinutes: item.DurationMinutes, TotalQuestions: item.TotalQuestions,
		CurrentSubtest: item.CurrentSubtest, Subtests: subtests,
		Questions: questions, Answers: answers, Score: float32Pointer(item.Score), CorrectCount: item.CorrectCount}
}

func attemptResultResponse(item entity.TryoutAttempt) api.AttemptResult {
	var score float32
	if item.Score != nil {
		score = float32(*item.Score)
	}
	correctCount := 0
	if item.CorrectCount != nil {
		correctCount = *item.CorrectCount
	}
	breakdown := item.ScoreBreakdown
	if breakdown == nil {
		breakdown = map[string]any{"_total": score}
	}
	return api.AttemptResult{AttemptId: item.ID, Tryout: api.TryoutRef{Id: item.TryoutID, Slug: item.TryoutSlug, Title: item.TryoutTitle},
		Status: api.AttemptStatus(item.Status), Score: score, CorrectCount: correctCount, TotalQuestions: item.TotalQuestions,
		StartedAt: timezone.InGMT7(item.StartedAt), SubmittedAt: timePointerGMT7(item.SubmittedAt), ScoreBreakdown: breakdown}
}

func attemptReviewResponse(item entity.TryoutAttempt) api.AttemptReview {
	items := make([]api.ReviewItem, 0, len(item.Questions))
	answers := make(map[int64][]string, len(item.Answers))
	correctByID := make(map[int64]bool, len(item.Answers))
	for _, answer := range item.Answers {
		answers[answer.QuestionID] = answer.Answer
		if answer.IsCorrect != nil {
			correctByID[answer.QuestionID] = *answer.IsCorrect
		}
	}
	for _, question := range item.Questions {
		options := make([]api.ReviewOption, 0, len(question.Options))
		correctAnswer := make([]string, 0)
		for _, option := range question.Options {
			options = append(options, api.ReviewOption{Id: option.ID, Label: option.Label, Content: sanitize.QuestionHTML(option.Content), IsCorrect: option.IsCorrect})
			if option.IsCorrect {
				correctAnswer = append(correctAnswer, option.Label)
			}
		}
		if question.Type == "true_false" || question.Type == "short_text" {
			if question.ShortAnswer != nil {
				correctAnswer = append(correctAnswer, *question.ShortAnswer)
			}
		}
		userAnswer := answers[question.QuestionID]
		if userAnswer == nil {
			userAnswer = []string{}
		}
		isCorrect := correctByID[question.QuestionID]
		points := float32(0)
		if isCorrect {
			points = 1
		}
		stem := sanitize.QuestionHTML(question.Stem)
		explanation := question.Explanation
		if explanation != nil {
			clean := sanitize.QuestionHTML(*explanation)
			explanation = &clean
		}
		items = append(items, api.ReviewItem{QuestionId: question.QuestionID, Subtest: question.Subtest,
			Type: api.QuestionType(question.Type), Stem: stem, Options: options,
			UserAnswer: userAnswer, CorrectAnswer: correctAnswer, IsCorrect: isCorrect,
			Explanation: explanation, Score: points})
	}
	var score float32
	if item.Score != nil {
		score = float32(*item.Score)
	}
	return api.AttemptReview{AttemptId: item.ID, Tryout: api.TryoutRef{Id: item.TryoutID, Slug: item.TryoutSlug, Title: item.TryoutTitle},
		Status: api.AttemptStatus(item.Status), Score: score, Items: items}
}
