package handler

import (
	"context"
	"errors"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func (h *TryoutEngineHandler) ListAdminTryouts(ctx context.Context, request api.ListAdminTryoutsRequestObject) (api.ListAdminTryoutsResponseObject, error) {
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	status := ""
	if request.Params.Status != nil {
		status = string(*request.Params.Status)
	}
	result, err := h.service.ListTryouts(ctx, status, page, perPage)
	if errors.Is(err, usecase.ErrInvalidTryoutEnginePage) || errors.Is(err, usecase.ErrInvalidTryoutEngineInput) {
		return api.ListAdminTryouts422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("query", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.ListAdminTryouts500JSONResponse]("list admin tryouts failed"), nil
	}
	data := make([]api.TryoutAdmin, 0, len(result.Items))
	for _, item := range result.Items {
		data = append(data, tryoutAdminResponse(item))
	}
	return api.ListAdminTryouts200JSONResponse(api.TryoutAdminPage{Data: data, Meta: pageMeta(result.Page, result.PerPage, result.Total, result.TotalPages)}), nil
}

func (h *TryoutEngineHandler) CreateAdminTryout(ctx context.Context, request api.CreateAdminTryoutRequestObject) (api.CreateAdminTryoutResponseObject, error) {
	if request.Body == nil || !tryoutEngineBodyHas(ctx, "slug", "title", "is_free", "status") {
		return tryoutEngineValidation[api.CreateAdminTryout422JSONResponse]("Field wajib tryout belum diisi"), nil
	}
	input := request.Body
	durationMinutes := 0
	if input.DurationMinutes != nil {
		durationMinutes = *input.DurationMinutes
	}
	created, err := h.service.CreateTryout(ctx, entity.Tryout{
		Slug: input.Slug, Title: input.Title, Description: input.Description,
		DurationMinutes: durationMinutes, IsFree: input.IsFree, Status: string(input.Status),
	})
	if errors.Is(err, repository.ErrTryoutEngineConflict) {
		return api.CreateAdminTryout409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug tryout sudah digunakan"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) {
		return tryoutEngineValidation[api.CreateAdminTryout422JSONResponse]("Data tryout tidak valid; periksa slug, judul, durasi, dan status"), nil
	}
	if errors.Is(err, repository.ErrTryoutNoQuestions) || errors.Is(err, repository.ErrTryoutNoSubtests) || errors.Is(err, repository.ErrTryoutSubtestEmpty) || errors.Is(err, repository.ErrTryoutSubtestMismatch) || errors.Is(err, repository.ErrTryoutIncompleteQuestions) {
		return tryoutEngineValidation[api.CreateAdminTryout422JSONResponse]("Tryout published perlu memiliki subtest dan soal siap digunakan"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.CreateAdminTryout500JSONResponse]("create admin tryout failed"), nil
	}
	return api.CreateAdminTryout201JSONResponse(tryoutAdminResponse(created)), nil
}

func (h *TryoutEngineHandler) GetAdminTryout(ctx context.Context, request api.GetAdminTryoutRequestObject) (api.GetAdminTryoutResponseObject, error) {
	item, err := h.service.GetTryout(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.GetAdminTryout404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.GetAdminTryout500JSONResponse]("get admin tryout failed"), nil
	}
	return api.GetAdminTryout200JSONResponse(tryoutAdminDetailResponse(item)), nil
}

func (h *TryoutEngineHandler) UpdateAdminTryout(ctx context.Context, request api.UpdateAdminTryoutRequestObject) (api.UpdateAdminTryoutResponseObject, error) {
	if request.Body == nil || len(tryoutEngineBodyFields(ctx)) == 0 {
		return tryoutEngineValidation[api.UpdateAdminTryout422JSONResponse]("Minimal satu field harus diisi"), nil
	}
	fields := tryoutEngineBodyFields(ctx)
	update := entity.TryoutUpdate{Slug: request.Body.Slug, Title: request.Body.Title, DurationMinutes: request.Body.DurationMinutes, IsFree: request.Body.IsFree}
	_, update.DescriptionSet = fields["description"]
	update.Description = request.Body.Description
	if request.Body.Status != nil {
		value := string(*request.Body.Status)
		update.Status = &value
	}
	updated, err := h.service.UpdateTryout(ctx, int64(request.Id), update)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.UpdateAdminTryout404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutEngineConflict) {
		return api.UpdateAdminTryout409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Slug tryout sudah digunakan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutDurationDerived) {
		return tryoutEngineValidation[api.UpdateAdminTryout422JSONResponse]("duration_minutes dihitung otomatis dari total durasi subtest; ubah daftar subtest"), nil
	}
	if errors.Is(err, repository.ErrTryoutNoSubtests) {
		return tryoutEngineValidation[api.UpdateAdminTryout422JSONResponse]("Tryout published harus memiliki minimal satu subtest"), nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestEmpty) {
		return tryoutEngineValidation[api.UpdateAdminTryout422JSONResponse]("Setiap subtest tryout published harus memiliki minimal satu soal"), nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestMismatch) {
		return tryoutEngineValidation[api.UpdateAdminTryout422JSONResponse]("Setiap soal tryout harus memakai subtest yang terdaftar"), nil
	}
	if errors.Is(err, repository.ErrTryoutNoQuestions) || errors.Is(err, repository.ErrTryoutIncompleteQuestions) || errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) {
		return tryoutEngineValidation[api.UpdateAdminTryout422JSONResponse]("Tryout tidak valid; tryout published perlu memiliki subtest dan soal siap digunakan tanpa draft"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.UpdateAdminTryout500JSONResponse]("update admin tryout failed"), nil
	}
	return api.UpdateAdminTryout200JSONResponse(tryoutAdminResponse(updated)), nil
}

func (h *TryoutEngineHandler) DeleteAdminTryout(ctx context.Context, request api.DeleteAdminTryoutRequestObject) (api.DeleteAdminTryoutResponseObject, error) {
	err := h.service.DeleteTryout(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.DeleteAdminTryout404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutEngineConflict) {
		return api.DeleteAdminTryout409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "Tryout masih memiliki attempt atau order"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.DeleteAdminTryout500JSONResponse]("delete admin tryout failed"), nil
	}
	return api.DeleteAdminTryout204Response{}, nil
}

func (h *TryoutEngineHandler) SetAdminTryoutQuestions(ctx context.Context, request api.SetAdminTryoutQuestionsRequestObject) (api.SetAdminTryoutQuestionsResponseObject, error) {
	if request.Body == nil || !tryoutEngineBodyHas(ctx, "question_ids") {
		return tryoutEngineValidation[api.SetAdminTryoutQuestions422JSONResponse]("question_ids wajib diisi"), nil
	}
	item, err := h.service.ReorderTryoutQuestions(ctx, int64(request.Id), request.Body.QuestionIds)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.SetAdminTryoutQuestions404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutNoQuestions) {
		return tryoutEngineValidation[api.SetAdminTryoutQuestions422JSONResponse]("Tryout published harus memiliki minimal satu soal"), nil
	}
	if errors.Is(err, repository.ErrTryoutIncompleteQuestions) {
		return tryoutEngineValidation[api.SetAdminTryoutQuestions422JSONResponse]("Tryout published tidak boleh berisi soal draft"), nil
	}
	if errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) || errors.Is(err, repository.ErrTryoutEngineConflict) {
		return tryoutEngineValidation[api.SetAdminTryoutQuestions422JSONResponse]("question_ids harus berisi seluruh soal milik tryout tanpa duplikat, kurang, atau lebih"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.SetAdminTryoutQuestions500JSONResponse]("reorder admin tryout questions failed"), nil
	}
	return api.SetAdminTryoutQuestions200JSONResponse(tryoutAdminDetailResponse(item)), nil
}

func (h *TryoutEngineHandler) SetAdminTryoutSubtests(ctx context.Context, request api.SetAdminTryoutSubtestsRequestObject) (api.SetAdminTryoutSubtestsResponseObject, error) {
	if request.Body == nil || !tryoutEngineBodyHas(ctx, "subtests") {
		return tryoutEngineValidation[api.SetAdminTryoutSubtests422JSONResponse]("subtests wajib diisi"), nil
	}
	inputs := make([]entity.TryoutSubtest, 0, len(request.Body.Subtests))
	for _, subtest := range request.Body.Subtests {
		inputs = append(inputs, entity.TryoutSubtest{Name: subtest.Name, DurationMinutes: subtest.DurationMinutes})
	}
	item, err := h.service.ReplaceTryoutSubtests(ctx, int64(request.Id), inputs)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.SetAdminTryoutSubtests404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if errors.Is(err, repository.ErrTryoutSubtestLocked) {
		return api.SetAdminTryoutSubtests409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("TRYOUT_PUBLISHED", "Subtest tryout published tidak dapat diubah; ubah status ke draft terlebih dahulu"))}, nil
	}
	if errors.Is(err, usecase.ErrInvalidTryoutEngineInput) || errors.Is(err, repository.ErrTryoutEngineInvalid) || errors.Is(err, repository.ErrTryoutEngineConflict) {
		return tryoutEngineValidation[api.SetAdminTryoutSubtests422JSONResponse]("Daftar subtest tidak valid; nama wajib unik dan durasi minimal 1 menit"), nil
	}
	if err != nil {
		return tryoutEngineInternal[api.SetAdminTryoutSubtests500JSONResponse]("replace admin tryout subtests failed"), nil
	}
	return api.SetAdminTryoutSubtests200JSONResponse(tryoutAdminDetailResponse(item)), nil
}

func (h *TryoutEngineHandler) ListUserTryouts(ctx context.Context, _ api.ListUserTryoutsRequestObject) (api.ListUserTryoutsResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.ListUserTryouts401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	items, err := h.service.ListUserTryouts(ctx, user.ID)
	if err != nil {
		return tryoutEngineInternal[api.ListUserTryouts500JSONResponse]("list user tryouts failed"), nil
	}
	data := make([]api.TryoutAccess, 0, len(items))
	for _, item := range items {
		var last *api.AttemptSummary
		if item.LastAttempt != nil {
			mapped := attemptSummaryResponse(*item.LastAttempt)
			last = &mapped
		}
		data = append(data, api.TryoutAccess{
			Id: item.ID, Slug: item.Slug, Title: item.Title, Description: item.Description,
			DurationMinutes: item.DurationMinutes, IsFree: item.IsFree, HasAccess: item.HasAccess, LastAttempt: last,
		})
	}
	return api.ListUserTryouts200JSONResponse(api.TryoutAccessList{Data: data}), nil
}

func (h *TryoutEngineHandler) GetUserTryout(ctx context.Context, request api.GetUserTryoutRequestObject) (api.GetUserTryoutResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetUserTryout401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	item, err := h.service.GetUserTryout(ctx, user.ID, request.Slug)
	if errors.Is(err, repository.ErrTryoutEngineNotFound) {
		return api.GetUserTryout404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Tryout tidak ditemukan"))}, nil
	}
	if err != nil {
		return tryoutEngineInternal[api.GetUserTryout500JSONResponse]("get user tryout failed"), nil
	}
	attempts := make([]api.AttemptSummary, 0, len(item.Attempts))
	for _, attempt := range item.Attempts {
		attempts = append(attempts, attemptSummaryResponse(attempt))
	}
	subtests := make([]api.TryoutSubtestPublic, 0, len(item.Subtests))
	for _, subtest := range item.Subtests {
		subtests = append(subtests, api.TryoutSubtestPublic{
			Name: subtest.Name, DurationMinutes: subtest.DurationMinutes, OrderIndex: subtest.OrderIndex,
		})
	}
	return api.GetUserTryout200JSONResponse(api.TryoutUserDetail{
		Id: item.ID, Slug: item.Slug, Title: item.Title, Description: item.Description,
		DurationMinutes: item.DurationMinutes, IsFree: item.IsFree, HasAccess: item.HasAccess,
		ActiveAttemptId: item.ActiveAttemptID, Attempts: attempts, Subtests: subtests,
	}), nil
}

func tryoutAdminResponse(item entity.Tryout) api.TryoutAdmin {
	return api.TryoutAdmin{Id: item.ID, Slug: item.Slug, Title: item.Title, Description: item.Description,
		DurationMinutes: item.DurationMinutes, IsFree: item.IsFree, Status: api.TryoutStatus(item.Status),
		CreatedAt: timezone.InGMT7(item.CreatedAt), UpdatedAt: timezone.InGMT7(item.UpdatedAt)}
}

func tryoutAdminDetailResponse(item entity.Tryout) api.TryoutAdminDetail {
	questions := make([]api.TryoutQuestionItem, 0, len(item.Questions))
	for _, question := range item.Questions {
		questions = append(questions, api.TryoutQuestionItem{Id: question.ID, Subtest: question.Subtest,
			Type: api.QuestionType(question.Type), Status: api.QuestionStatus(question.Status),
			OrderIndex: question.OrderIndex})
	}
	subtests := make([]api.TryoutSubtest, 0, len(item.Subtests))
	for _, subtest := range item.Subtests {
		subtests = append(subtests, api.TryoutSubtest{
			Id: subtest.ID, Name: subtest.Name, DurationMinutes: subtest.DurationMinutes,
			OrderIndex: subtest.OrderIndex, QuestionCount: subtest.QuestionCount,
		})
	}
	return api.TryoutAdminDetail{Id: item.ID, Slug: item.Slug, Title: item.Title, Description: item.Description,
		DurationMinutes: item.DurationMinutes, IsFree: item.IsFree, Status: api.TryoutStatus(item.Status),
		CreatedAt: timezone.InGMT7(item.CreatedAt), UpdatedAt: timezone.InGMT7(item.UpdatedAt),
		Questions: questions, Subtests: subtests}
}
