package handler

import (
	"context"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/usecase"
)

type PaymentsService interface {
	CreateOrder(context.Context, int64, int64) (entity.Order, bool, error)
	ListUserOrders(context.Context, int64, int, int) (entity.OrderPage, error)
	GetUserOrder(context.Context, int64, int64) (entity.OrderDetail, error)
	SyncUserOrder(context.Context, int64, int64) (entity.OrderDetail, error)
	ListAdminOrders(context.Context, entity.OrderFilter, int, int) (entity.OrderPage, error)
	GetAdminOrder(context.Context, int64) (entity.OrderDetail, error)
	ListAdminEntitlements(context.Context, entity.EntitlementFilter, int, int) (entity.EntitlementPage, error)
	GrantAdminEntitlement(context.Context, int64, int64) (entity.Entitlement, error)
	RevokeAdminEntitlement(context.Context, int64) error
	ProcessDokuWebhook(context.Context, usecase.WebhookHeaders, []byte) (bool, error)
	UserDashboard(context.Context, int64) (entity.UserDashboard, error)
	AdminDashboard(context.Context) (entity.AdminDashboard, error)
}

type PaymentsHandler struct {
	service PaymentsService
}

func NewPaymentsHandler(service PaymentsService) *PaymentsHandler {
	return &PaymentsHandler{service: service}
}

var _ PaymentsService = (*usecase.Payments)(nil)
