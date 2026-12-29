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

func (h *TryoutEngineHandler) ListAdminQuestions(ctx context.Context, request api.ListAdminQuestionsRequestObject) (api.ListAdminQuestionsResponseObject, error) {
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	filter := entity.QuestionFilter{TryoutID: request.Params.TryoutId}
	if request.Params.Subtest != nil {
		filter.Subtest = *request.Params.Subtest
	}
	if request.Params.Type != nil {
		filter.Type = string(*request.Params.Type)
	}
	if request.Params.Status != nil {
		filter.Status = string(*request.Params.Status)
	}
	if request.Params.Q != nil {
		filter.Query = *request.Params.Q
	}
	result, err := h.service.ListQuestions(ctx, filter, page, perPage)
	if errors.Is(err, usecase.ErrInvalidTryoutEnginePage) || errors.Is(err, usecase.ErrInvalidTryoutEngineInput) {
		return api.ListAdminQuestions422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("query", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.ListAdminQuestions500JSONResponse]("list admin questions failed"), nil
	}
	data := make([]api.QuestionListItem, 0, len(result.Items))
	for _, item := range result.Items {
		data = append(data, api.QuestionListItem{Id: item.ID, TryoutId: item.TryoutID, OrderIndex: item.OrderIndex, Subtest: item.Subtest, Type: api.QuestionType(item.Type), Status: api.QuestionStatus(item.Status), CreatedAt: timezone.InGMT7(item.CreatedAt)})
	}
	return api.ListAdminQuestions200JSONResponse(api.QuestionListPage{Data: data, Meta: pageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *TryoutEngineHandler) CreateAdminQuestion(ctx context.Context, request api.CreateAdminQuestionRequestObject) (api.CreateAdminQuestionResponseObject, error) {
	if request.Body == nil || !tryoutEngineBodyHas(ctx, "tryout_id", "subtest", "type", "stem") {
		return tryoutEngineValidation[api.CreateAdminQuestion422JSONResponse]("tryout_id, subtest, type, dan stem wajib diisi"), nil
	}
	if request.Body.TryoutId <= 0 {
		return tryoutEngineValidation[api.CreateAdminQuestion422JSONResponse]("tryout_id tidak valid"), nil
	}
	item := entity.Question{
		TryoutID: request.Body.TryoutId,
		Subtest:  request.Body.Subtest, Type: string(request.Body.Type), Status: "ready", Stem: request.Body.Stem,
		Explanation: request.Body.Explanation, ShortAnswer: request.Body.ShortAnswer,
	}
	if request.Body.Status != nil {
		item.Status = string(*request.Body.Status)
	}
	if user, ok := requestctx.User(ctx); ok {
		item.CreatedBy = &user.ID
	}
	if request.Body.Options != nil {
		item.Options = questionOptionsFromInput(*request.Body.Options)
	}
	created, err := h.service.CreateQuestion(ctx, item)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return tryoutEngineValidation[api.CreateAdminQuestion422JSONResponse]("tryout_id tidak ditemukan"), nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestMismatch) {
		return tryoutEngineValidation[api.CreateAdminQuestion422JSONResponse]("Subtest soal tidak terdaftar pada konfigurasi subtest tryout"), nil
	}
	if errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) {
		return tryoutEngineValidation[api.CreateAdminQuestion422JSONResponse]("Data soal atau opsi tidak valid untuk tipe soal"), nil
	}
	if errors.Is(err, repository.ErrTryoutEngineConflict) {
		return tryoutEngineValidation[api.CreateAdminQuestion422JSONResponse]("Soal draft tidak diizinkan pada tryout published"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.CreateAdminQuestion500JSONResponse]("create admin question failed"), nil
	}
	return api.CreateAdminQuestion201JSONResponse(questionAdminResponse(created)), nil
}

func (h *TryoutEngineHandler) GetAdminQuestion(ctx context.Context, request api.GetAdminQuestionRequestObject) (api.GetAdminQuestionResponseObject, error) {
	item, err := h.service.GetQuestion(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.GetAdminQuestion404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Soal tidak ditemukan"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.GetAdminQuestion500JSONResponse]("get admin question failed"), nil
	}
	return api.GetAdminQuestion200JSONResponse(questionAdminResponse(item)), nil
}

func (h *TryoutEngineHandler) UpdateAdminQuestion(ctx context.Context, request api.UpdateAdminQuestionRequestObject) (api.UpdateAdminQuestionResponseObject, error) {
	if request.Body == nil || len(tryoutEngineBodyFields(ctx)) == 0 {
		return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("Minimal satu field harus diisi"), nil
	}
	fields := tryoutEngineBodyFields(ctx)
	update := entity.QuestionUpdate{}
	if _, update.SubtestSet = fields["subtest"]; update.SubtestSet {
		if request.Body.Subtest == nil {
			return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("subtest tidak boleh null"), nil
		}
		update.Subtest = *request.Body.Subtest
	}
	if _, update.TypeSet = fields["type"]; update.TypeSet {
		if request.Body.Type == nil {
			return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("type tidak boleh null"), nil
		}
		update.Type = string(*request.Body.Type)
	}
	if _, update.StatusSet = fields["status"]; update.StatusSet {
		if request.Body.Status == nil {
			return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("status tidak boleh null"), nil
		}
		update.Status = string(*request.Body.Status)
	}
	if _, update.StemSet = fields["stem"]; update.StemSet {
		if request.Body.Stem == nil {
			return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("stem tidak boleh null"), nil
		}
		update.Stem = *request.Body.Stem
	}
	if _, update.ExplanationSet = fields["explanation"]; update.ExplanationSet {
		update.Explanation = request.Body.Explanation
	}
	if _, update.ShortAnswerSet = fields["short_answer"]; update.ShortAnswerSet {
		update.ShortAnswer = request.Body.ShortAnswer
	}
	if _, update.OptionsSet = fields["options"]; update.OptionsSet {
		if request.Body.Options == nil {
			return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("options tidak boleh null"), nil
		}
		update.Options = questionOptionsFromInput(*request.Body.Options)
	}
	updated, err := h.service.UpdateQuestion(ctx, int64(request.Id), update)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.UpdateAdminQuestion404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Soal tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutEngineConflict) {
		return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("Soal draft tidak diizinkan pada tryout published"), nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestMismatch) {
		return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("Subtest soal tidak terdaftar pada konfigurasi subtest tryout"), nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestEmpty) {
		return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("Perpindahan subtest akan mengosongkan subtest asal pada tryout published"), nil
	}
	if errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) {
		return tryoutEngineValidation[api.UpdateAdminQuestion422JSONResponse]("Update soal atau opsi tidak valid untuk tipe soal"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.UpdateAdminQuestion500JSONResponse]("update admin question failed"), nil
	}
	return api.UpdateAdminQuestion200JSONResponse(questionAdminResponse(updated)), nil
}

func (h *TryoutEngineHandler) DeleteAdminQuestion(ctx context.Context, request api.DeleteAdminQuestionRequestObject) (api.DeleteAdminQuestionResponseObject, error) {
	err := h.service.DeleteQuestion(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.DeleteAdminQuestion404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Soal tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutNoQuestions) {
		return tryoutEngineValidation[api.DeleteAdminQuestion422JSONResponse]("Soal terakhir tidak dapat dihapus dari tryout published"), nil
	}
	if errors.Is(err, repository.ErrTryoutIncompleteQuestions) {
		return tryoutEngineValidation[api.DeleteAdminQuestion422JSONResponse]("Soal tidak dapat dihapus karena tryout published akan berisi draft"), nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestEmpty) {
		return tryoutEngineValidation[api.DeleteAdminQuestion422JSONResponse]("Soal terakhir pada subtest tidak dapat dihapus dari tryout published"), nil
	}
	if errors.Is(err, repository.ErrTryoutEngineConflict) {
		return api.DeleteAdminQuestion409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Soal masih dipakai data lain"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.DeleteAdminQuestion500JSONResponse]("delete admin question failed"), nil
	}
	return api.DeleteAdminQuestion204Response{}, nil
}

func questionOptionsFromInput(options []api.QuestionOptionInput) []entity.QuestionOption {
	items := make([]entity.QuestionOption, 0, len(options))
	for _, option := range options {
		items = append(items, entity.QuestionOption{Label: option.Label, Content: option.Content, IsCorrect: option.IsCorrect, OrderIndex: option.OrderIndex})
	}
	return items
}

func questionAdminResponse(item entity.Question) api.QuestionAdmin {
	options := make([]api.QuestionOptionAdmin, 0, len(item.Options))
	for _, option := range item.Options {
		options = append(options, api.QuestionOptionAdmin{Id: option.ID, Label: option.Label, Content: sanitize.QuestionHTML(option.Content), IsCorrect: option.IsCorrect, OrderIndex: option.OrderIndex})
	}
	stem := sanitize.QuestionHTML(item.Stem)
	explanation := item.Explanation
	if explanation != nil {
		clean := sanitize.QuestionHTML(*explanation)
		explanation = &clean
	}
	return api.QuestionAdmin{
		Id: item.ID, TryoutId: item.TryoutID, OrderIndex: item.OrderIndex,
		Subtest: item.Subtest, Type: api.QuestionType(item.Type), Status: api.QuestionStatus(item.Status), Stem: stem,
		Explanation: explanation, ShortAnswer: item.ShortAnswer,
		Options: options, CreatedBy: item.CreatedBy, CreatedAt: timezone.InGMT7(item.CreatedAt), UpdatedAt: timezone.InGMT7(item.UpdatedAt),
	}
}
