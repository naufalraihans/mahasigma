package handler

import (
	"context"
	"errors"
	"log/slog"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/requestctx"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func (h *PaymentsHandler) CreateOrder(ctx context.Context, request api.CreateOrderRequestObject) (api.CreateOrderResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.CreateOrder401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if request.Body == nil || request.Body.PackageId <= 0 {
		return api.CreateOrder422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("package_id", "package_id harus bilangan positif"))}, nil
	}
	if h == nil || h.service == nil {
		return api.CreateOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	item, created, err := h.service.CreateOrder(ctx, user.ID, request.Body.PackageId)
	switch {
	case errors.Is(err, usecase.ErrInvalidOrderInput):
		return api.CreateOrder422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("package_id", "package_id harus bilangan positif"))}, nil
	case errors.Is(err, repository.ErrOrderPackageNotFound):
		return api.CreateOrder404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	case errors.Is(err, repository.ErrOrderZeroPrice):
		return api.CreateOrder422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("package_id", "Paket aktif tidak memiliki harga yang dapat dibayar"))}, nil
	case errors.Is(err, repository.ErrOrderAlreadyEntitled):
		return api.CreateOrder409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("SUDAH_PUNYA_PAKET", "Anda sudah memiliki paket ini"))}, nil
	case errors.Is(err, repository.ErrOrderUserNotFound):
		return api.CreateOrder404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "User tidak ditemukan"))}, nil
	case errors.Is(err, usecase.ErrPaymentGateway):
		return api.CreateOrder502JSONResponse{PaymentGatewayErrorJSONResponse: api.PaymentGatewayErrorJSONResponse(errorResponse("PAYMENT_GATEWAY_ERROR", "Gagal memproses transaksi ke payment gateway"))}, nil
	case err != nil:
		slog.Error("create order failed")
		return api.CreateOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	response := orderResponse(item)
	if created {
		return api.CreateOrder201JSONResponse(response), nil
	}
	return api.CreateOrder200JSONResponse(response), nil
}

func (h *PaymentsHandler) ListUserOrders(ctx context.Context, request api.ListUserOrdersRequestObject) (api.ListUserOrdersResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.ListUserOrders401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if h == nil || h.service == nil {
		return api.ListUserOrders500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	result, err := h.service.ListUserOrders(ctx, user.ID, page, perPage)
	if errors.Is(err, usecase.ErrInvalidOrderPage) {
		return api.ListUserOrders422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("page", "Parameter pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list user orders failed")
		return api.ListUserOrders500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.OrderSummary, 0, len(result.Items))
	for _, item := range result.Items {
		data = append(data, orderSummaryResponse(item))
	}
	return api.ListUserOrders200JSONResponse(api.OrderPage{
		Data: data,
		Meta: pageMeta(result.Page, result.PerPage, result.Total, result.TotalPages),
	}), nil
}

func (h *PaymentsHandler) GetUserOrder(ctx context.Context, request api.GetUserOrderRequestObject) (api.GetUserOrderResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.GetUserOrder401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if h == nil || h.service == nil {
		return api.GetUserOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	detail, err := h.service.GetUserOrder(ctx, user.ID, int64(request.OrderId))
	if errors.Is(err, repository.ErrOrderNotFound) {
		return api.GetUserOrder404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Order tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get user order failed")
		return api.GetUserOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetUserOrder200JSONResponse(orderDetailResponse(detail)), nil
}

func (h *PaymentsHandler) SyncUserOrder(ctx context.Context, request api.SyncUserOrderRequestObject) (api.SyncUserOrderResponseObject, error) {
	user, ok := requestctx.User(ctx)
	if !ok {
		return api.SyncUserOrder401JSONResponse{UnauthorizedJSONResponse: api.UnauthorizedJSONResponse(errorResponse("UNAUTHORIZED", "Silakan login terlebih dahulu"))}, nil
	}
	if h == nil || h.service == nil {
		return api.SyncUserOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	detail, err := h.service.SyncUserOrder(ctx, user.ID, int64(request.OrderId))
	switch {
	case errors.Is(err, repository.ErrOrderNotFound):
		return api.SyncUserOrder404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Order tidak ditemukan"))}, nil
	case errors.Is(err, usecase.ErrPaymentGateway):
		return api.SyncUserOrder502JSONResponse{PaymentGatewayErrorJSONResponse: api.PaymentGatewayErrorJSONResponse(errorResponse("PAYMENT_GATEWAY_ERROR", "Gagal mengecek status pembayaran ke payment gateway"))}, nil
	case err != nil:
		slog.Error("sync user order failed")
		return api.SyncUserOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.SyncUserOrder200JSONResponse(orderDetailResponse(detail)), nil
}

func (h *PaymentsHandler) ListAdminOrders(ctx context.Context, request api.ListAdminOrdersRequestObject) (api.ListAdminOrdersResponseObject, error) {
	if h == nil || h.service == nil {
		return api.ListAdminOrders500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	filter := entity.OrderFilter{UserID: request.Params.UserId, PackageID: request.Params.PackageId}
	if request.Params.Status != nil {
		filter.Status = string(*request.Params.Status)
	}
	if request.Params.Q != nil {
		filter.Query = *request.Params.Q
	}
	result, err := h.service.ListAdminOrders(ctx, filter, page, perPage)
	if errors.Is(err, usecase.ErrInvalidOrderPage) || errors.Is(err, usecase.ErrInvalidOrderInput) {
		return api.ListAdminOrders422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("query", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin orders failed")
		return api.ListAdminOrders500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.OrderSummary, 0, len(result.Items))
	for _, item := range result.Items {
		data = append(data, orderSummaryResponse(item))
	}
	return api.ListAdminOrders200JSONResponse(api.AdminOrderPage{
		Data: data,
		Meta: pageMeta(result.Page, result.PerPage, result.Total, result.TotalPages),
	}), nil
}

func (h *PaymentsHandler) GetAdminOrder(ctx context.Context, request api.GetAdminOrderRequestObject) (api.GetAdminOrderResponseObject, error) {
	if h == nil || h.service == nil {
		return api.GetAdminOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	detail, err := h.service.GetAdminOrder(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrOrderNotFound) {
		return api.GetAdminOrder404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Order tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("get admin order failed")
		return api.GetAdminOrder500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GetAdminOrder200JSONResponse(adminOrderDetailResponse(detail)), nil
}

func orderPackageRef(item entity.Order) api.OrderPackageRef {
	return api.OrderPackageRef{Id: item.PackageID, Slug: item.PackageSlug, Name: item.PackageName}
}

func orderResponse(item entity.Order) api.Order {
	return api.Order{
		Id: item.ID, OrderCode: item.OrderCode, Status: api.OrderStatus(item.Status), Amount: item.Amount,
		Package: orderPackageRef(item), PaymentToken: item.PaymentToken, PaymentUrl: item.PaymentURL,
		CreatedAt: timezone.InGMT7(item.CreatedAt), PaymentExpiresAt: timePointerGMT7(item.PaymentExpiresAt),
		PaidAt: timePointerGMT7(item.PaidAt),
	}
}

func orderSummaryResponse(item entity.Order) api.OrderSummary {
	return api.OrderSummary{
		Id: item.ID, OrderCode: item.OrderCode, Status: api.OrderStatus(item.Status), Amount: item.Amount,
		Package: orderPackageRef(item), CreatedAt: timezone.InGMT7(item.CreatedAt),
		PaymentExpiresAt: timePointerGMT7(item.PaymentExpiresAt), PaidAt: timePointerGMT7(item.PaidAt),
	}
}

func orderDetailResponse(item entity.OrderDetail) api.OrderDetail {
	order := orderResponse(item.Order)
	var entitlement *api.Entitlement
	if item.Entitlement != nil {
		mapped := entitlementResponse(*item.Entitlement)
		entitlement = &mapped
	}
	return api.OrderDetail{
		Id: order.Id, OrderCode: order.OrderCode, Status: order.Status, Amount: order.Amount,
		Package: order.Package, PaymentToken: order.PaymentToken, PaymentUrl: order.PaymentUrl,
		CreatedAt: order.CreatedAt, PaymentExpiresAt: order.PaymentExpiresAt, PaidAt: order.PaidAt,
		Entitlement: entitlement,
	}
}

func adminOrderDetailResponse(item entity.OrderDetail) api.AdminOrderDetail {
	order := orderResponse(item.Order)
	var entitlement *api.Entitlement
	if item.Entitlement != nil {
		mapped := entitlementResponse(*item.Entitlement)
		entitlement = &mapped
	}
	webhooks := make([]api.PaymentWebhook, 0, len(item.Webhooks))
	for _, webhook := range item.Webhooks {
		webhooks = append(webhooks, api.PaymentWebhook{
			Id: webhook.ID, Provider: webhook.Provider, OrderCode: webhook.OrderCode,
			TransactionStatus: webhook.TransactionStatus, ProcessedAt: timezone.InGMT7(webhook.ProcessedAt),
		})
	}
	return api.AdminOrderDetail{
		Id: order.Id, OrderCode: order.OrderCode, Status: order.Status, Amount: order.Amount,
		Package: order.Package, PaymentToken: order.PaymentToken, PaymentUrl: order.PaymentUrl,
		CreatedAt: order.CreatedAt, PaymentExpiresAt: order.PaymentExpiresAt, PaidAt: order.PaidAt,
		Entitlement: entitlement, Webhooks: webhooks,
	}
}
