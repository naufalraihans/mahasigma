package handler

import (
	"context"
	"log/slog"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/requestctx"
)

func (h *PaymentsHandler) GetUserDashboard(ctx context.Context, _ api.GetUserDashboardRequestObject) (api.GetUserDashboardResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetUserDashboard401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if h == nil || h.service == nil {
		return api.GetUserDashboard500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	item, err := h.service.UserDashboard(ctx, user.ID)
	if err != nil {
		slog.Error("get user dashboard failed")
		return api.GetUserDashboard500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	attempts := make([]api.AttemptSummary, 0, len(item.Attempts))
	for _, attempt := range item.Attempts {
		attempts = append(attempts, attemptSummaryResponse(attempt))
	}
	entitlements := make([]api.Entitlement, 0, len(item.ActiveEntitlements))
	for _, entitlement := range item.ActiveEntitlements {
		entitlements = append(entitlements, entitlementResponse(entitlement))
	}
	scores := make([]api.SubtestScore, 0, len(item.SubtestScores))
	for _, score := range item.SubtestScores {
		scores = append(scores, api.SubtestScore{
			Subtest: score.Subtest, AverageScore: float32(score.AverageScore),
			Correct: score.Correct, Total: score.Total,
		})
	}
	return api.GetUserDashboard200JSONResponse(api.UserDashboard{
		AttemptsTotal: item.AttemptsTotal, BestScore: float32Pointer(item.BestScore),
		Attempts: attempts, ActiveEntitlements: entitlements, SubtestScores: scores,
	}), nil
}

func (h *PaymentsHandler) GetAdminDashboard(ctx context.Context, _ api.GetAdminDashboardRequestObject) (api.GetAdminDashboardResponseObject, error) {
	if h == nil || h.service == nil {
		return api.GetAdminDashboard500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	item, err := h.service.AdminDashboard(ctx)
	if err != nil {
		slog.Error("get admin dashboard failed")
		return api.GetAdminDashboard500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminDashboard200JSONResponse(api.AdminDashboard{
		UsersTotal: item.UsersTotal, TryoutsTotal: item.TryoutsTotal, QuestionsTotal: item.QuestionsTotal,
		OrdersPaidTotal: item.OrdersPaidTotal, RevenueTotal: item.RevenueTotal, PendingOrders: item.PendingOrders,
	}), nil
}
