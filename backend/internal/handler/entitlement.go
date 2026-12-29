package handler

import (
	"context"
	"errors"
	"log/slog"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
	"mahasigma/backend/internal/usecase"
)

func (h *PaymentsHandler) ListAdminEntitlements(ctx context.Context, request api.ListAdminEntitlementsRequestObject) (api.ListAdminEntitlementsResponseObject, error) {
	if h == nil || h.service == nil {
		return api.ListAdminEntitlements500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	page, perPage := packagePaginationParams(request.Params.Page, request.Params.PerPage)
	filter := entity.EntitlementFilter{
		UserID:     request.Params.UserId,
		PackageID:  request.Params.PackageId,
		ActiveOnly: request.Params.ActiveOnly != nil && *request.Params.ActiveOnly,
	}
	result, err := h.service.ListAdminEntitlements(ctx, filter, page, perPage)
	if errors.Is(err, usecase.ErrInvalidOrderPage) || errors.Is(err, usecase.ErrInvalidEntitlementInput) {
		return api.ListAdminEntitlements422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("query", "Filter atau pagination tidak valid"))}, nil
	}
	if err != nil {
		slog.Error("list admin entitlements failed")
		return api.ListAdminEntitlements500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	data := make([]api.Entitlement, 0, len(result.Items))
	for _, item := range result.Items {
		data = append(data, entitlementResponse(item))
	}
	return api.ListAdminEntitlements200JSONResponse(api.EntitlementPage{
		Data: data,
		Meta: pageMeta(result.Page, result.PerPage, result.Total, result.TotalPages),
	}), nil
}

func (h *PaymentsHandler) GrantAdminEntitlement(ctx context.Context, request api.GrantAdminEntitlementRequestObject) (api.GrantAdminEntitlementResponseObject, error) {
	if request.Body == nil || request.Body.UserId <= 0 {
		return api.GrantAdminEntitlement422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("user_id", "user_id harus bilangan positif"))}, nil
	}
	if request.Body.PackageId <= 0 {
		return api.GrantAdminEntitlement422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("package_id", "package_id harus bilangan positif"))}, nil
	}
	if h == nil || h.service == nil {
		return api.GrantAdminEntitlement500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	item, err := h.service.GrantAdminEntitlement(ctx, request.Body.UserId, request.Body.PackageId)
	switch {
	case errors.Is(err, usecase.ErrInvalidEntitlementInput):
		return api.GrantAdminEntitlement422JSONResponse{ValidationErrorJSONResponse: api.ValidationErrorJSONResponse(validationResponse("body", "user_id dan package_id harus bilangan positif"))}, nil
	case errors.Is(err, repository.ErrEntitlementUserNotFound):
		return api.GrantAdminEntitlement404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "User tidak ditemukan"))}, nil
	case errors.Is(err, repository.ErrEntitlementPackageNotFound):
		return api.GrantAdminEntitlement404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Paket tidak ditemukan"))}, nil
	case errors.Is(err, repository.ErrEntitlementConflict):
		return api.GrantAdminEntitlement409JSONResponse{ConflictJSONResponse: api.ConflictJSONResponse(errorResponse("CONFLICT", "User sudah memiliki entitlement aktif untuk paket ini"))}, nil
	case err != nil:
		slog.Error("grant admin entitlement failed")
		return api.GrantAdminEntitlement500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.GrantAdminEntitlement201JSONResponse(entitlementResponse(item)), nil
}

func (h *PaymentsHandler) RevokeAdminEntitlement(ctx context.Context, request api.RevokeAdminEntitlementRequestObject) (api.RevokeAdminEntitlementResponseObject, error) {
	if h == nil || h.service == nil {
		return api.RevokeAdminEntitlement500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	err := h.service.RevokeAdminEntitlement(ctx, int64(request.Id))
	if errors.Is(err, repository.ErrEntitlementNotFound) {
		return api.RevokeAdminEntitlement404JSONResponse{NotFoundJSONResponse: api.NotFoundJSONResponse(errorResponse("NOT_FOUND", "Entitlement tidak ditemukan"))}, nil
	}
	if err != nil {
		slog.Error("revoke admin entitlement failed")
		return api.RevokeAdminEntitlement500JSONResponse{InternalErrorJSONResponse: api.InternalErrorJSONResponse(internalErrorResponse())}, nil
	}
	return api.RevokeAdminEntitlement204Response{}, nil
}

func entitlementResponse(item entity.Entitlement) api.Entitlement {
	return api.Entitlement{
		Id: item.ID, UserId: item.UserID, PackageId: item.PackageID, OrderId: item.OrderID,
		GrantedAt: timezone.InGMT7(item.GrantedAt),
		ExpiresAt: timePointerGMT7(item.ExpiresAt),
		RevokedAt: timePointerGMT7(item.RevokedAt),
	}
}
