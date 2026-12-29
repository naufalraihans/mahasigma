package usecase

import (
	"context"
	"crypto/rand"
	"errors"
	"math"
	"math/big"
	"strings"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/platform/payment"
	"mahasigma/backend/internal/repository"
	"mahasigma/backend/internal/timezone"
)

const orderCodeAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

var (
	ErrInvalidOrderPage        = errors.New("invalid order pagination")
	ErrInvalidOrderInput       = errors.New("invalid order input")
	ErrInvalidEntitlementInput = errors.New("invalid entitlement input")
	ErrPaymentGateway          = errors.New("payment gateway error")
)

type PaymentGateway interface {
	Configured() bool
	CreatePayment(context.Context, string, []byte) (payment.CreateResult, error)
	CheckStatus(context.Context, string) (payment.CheckStatusResult, error)
	VerifyWebhookSignature(clientID, requestID, timestamp, signature string, rawBody []byte) bool
}

type PaymentsRepository interface {
	PrepareOrder(context.Context, repository.OrderPrepareParams) (entity.Order, entity.OrderCreateOutcome, error)
	CompleteOrderPayment(context.Context, int64, string, string, time.Time) (entity.Order, error)
	FailOrderPayment(context.Context, int64) error
	ExpireUserOrders(context.Context, int64) error
	ExpirePendingOrders(context.Context) error
	CountUserOrders(context.Context, int64) (int, error)
	ListUserOrders(context.Context, int64, int64, int64) ([]entity.Order, error)
	GetUserOrder(context.Context, int64, int64) (entity.Order, error)
	GetOrder(context.Context, int64) (entity.Order, error)
	GetEntitlementByOrderID(context.Context, int64) (*entity.Entitlement, error)
	OrderStatusCheckThrottled(context.Context, int64) (bool, error)
	ApplySyncStatus(context.Context, int64, int64, string, *big.Rat) (entity.Order, error)
	ApplyWebhookStatus(context.Context, string, string, *big.Rat) error
	InsertPaymentWebhook(context.Context, string, string, *string, []byte) error
	CountAdminOrders(context.Context, entity.OrderFilter) (int, error)
	ListAdminOrders(context.Context, entity.OrderFilter, int64, int64) ([]entity.Order, error)
	ListPaymentWebhooks(context.Context, string) ([]entity.PaymentWebhook, error)
	CountEntitlements(context.Context, entity.EntitlementFilter) (int, error)
	ListEntitlements(context.Context, entity.EntitlementFilter, int64, int64) ([]entity.Entitlement, error)
	GrantEntitlement(context.Context, int64, int64) (entity.Entitlement, error)
	RevokeEntitlement(context.Context, int64) error
	UserDashboard(context.Context, int64) (entity.UserDashboard, error)
	AdminDashboard(context.Context) (entity.AdminDashboard, error)
}

type Payments struct {
	repository       PaymentsRepository
	gateway          PaymentGateway
	publicBaseURL    string
	orderExpiryHours int
}

func NewPayments(repository PaymentsRepository, gateway PaymentGateway, publicBaseURL string, orderExpiryHours int) *Payments {
	if orderExpiryHours <= 0 {
		orderExpiryHours = 24
	}
	return &Payments{
		repository:       repository,
		gateway:          gateway,
		publicBaseURL:    strings.TrimRight(publicBaseURL, "/"),
		orderExpiryHours: orderExpiryHours,
	}
}

func (s *Payments) CreateOrder(ctx context.Context, userID, packageID int64) (entity.Order, bool, error) {
	if userID <= 0 || packageID <= 0 {
		return entity.Order{}, false, ErrInvalidOrderInput
	}
	expiryHours := s.orderExpiryHours
	callbackURL := s.publicBaseURL + "/transaksi"
	dueMinutes := expiryHours * 60
	order, outcome, err := s.repository.PrepareOrder(ctx, repository.OrderPrepareParams{
		UserID:      userID,
		PackageID:   packageID,
		ExpiryHours: expiryHours,
		GenerateCode: func() (string, error) {
			return generateOrderCode(timezone.Now())
		},
		BuildPaymentRequest: func(orderCode string, amount int, email string) (string, string, error) {
			requestID, err := payment.NewRequestID()
			if err != nil {
				return "", "", err
			}
			body, err := payment.BuildCreatePaymentBody(orderCode, amount, callbackURL, dueMinutes, email)
			if err != nil {
				return "", "", err
			}
			return requestID, string(body), nil
		},
	})
	if err != nil {
		return entity.Order{}, false, err
	}
	if outcome == entity.OrderCreateReusedReady {
		return order, false, nil
	}

	if order.PaymentRequestID == nil || order.PaymentRequestBody == nil ||
		*order.PaymentRequestID == "" || *order.PaymentRequestBody == "" {
		return entity.Order{}, false, ErrPaymentGateway
	}
	if s.gateway == nil || !s.gateway.Configured() {
		return entity.Order{}, false, ErrPaymentGateway
	}
	result, err := s.gateway.CreatePayment(ctx, *order.PaymentRequestID, []byte(*order.PaymentRequestBody))
	if err != nil {
		if errors.Is(err, payment.ErrRejected) {
			if failErr := s.repository.FailOrderPayment(ctx, order.ID); failErr != nil {
				return entity.Order{}, false, failErr
			}
		}
		// Definite rejections mark the order failed; ambiguous/unavailable/invalid
		// responses keep the pending order with its stored request for retry.
		return entity.Order{}, false, ErrPaymentGateway
	}
	expiresAt := order.CreatedAt.Add(time.Duration(expiryHours) * time.Hour)
	if result.ExpiredAt != nil {
		expiresAt = *result.ExpiredAt
	}
	completed, err := s.repository.CompleteOrderPayment(ctx, order.ID, result.TokenID, result.URL, expiresAt)
	if err != nil {
		return entity.Order{}, false, err
	}
	return completed, outcome == entity.OrderCreateNew, nil
}

func (s *Payments) ListUserOrders(ctx context.Context, userID int64, page, perPage int) (entity.OrderPage, error) {
	limit, offset, err := paymentsPagination(page, perPage)
	if err != nil {
		return entity.OrderPage{}, err
	}
	if err := s.repository.ExpireUserOrders(ctx, userID); err != nil {
		return entity.OrderPage{}, err
	}
	total, err := s.repository.CountUserOrders(ctx, userID)
	if err != nil {
		return entity.OrderPage{}, err
	}
	items, err := s.repository.ListUserOrders(ctx, userID, limit, offset)
	if err != nil {
		return entity.OrderPage{}, err
	}
	return entity.OrderPage{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: paymentsTotalPages(total, perPage)}, nil
}

func (s *Payments) GetUserOrder(ctx context.Context, userID, orderID int64) (entity.OrderDetail, error) {
	if orderID <= 0 {
		return entity.OrderDetail{}, repository.ErrOrderNotFound
	}
	if err := s.repository.ExpireUserOrders(ctx, userID); err != nil {
		return entity.OrderDetail{}, err
	}
	order, err := s.repository.GetUserOrder(ctx, userID, orderID)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	return s.loadOrderDetail(ctx, order)
}

func (s *Payments) SyncUserOrder(ctx context.Context, userID, orderID int64) (entity.OrderDetail, error) {
	if orderID <= 0 {
		return entity.OrderDetail{}, repository.ErrOrderNotFound
	}
	if err := s.repository.ExpireUserOrders(ctx, userID); err != nil {
		return entity.OrderDetail{}, err
	}
	order, err := s.repository.GetUserOrder(ctx, userID, orderID)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	if order.Status == "paid" || order.Status == "failed" || order.Status == "canceled" {
		return s.loadOrderDetail(ctx, order)
	}
	throttled, err := s.repository.OrderStatusCheckThrottled(ctx, order.ID)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	if throttled {
		return s.loadOrderDetail(ctx, order)
	}
	if s.gateway == nil || !s.gateway.Configured() {
		return entity.OrderDetail{}, ErrPaymentGateway
	}
	statusResult, err := s.gateway.CheckStatus(ctx, order.OrderCode)
	if err != nil {
		return entity.OrderDetail{}, ErrPaymentGateway
	}
	updated, err := s.repository.ApplySyncStatus(ctx, order.ID, userID, statusResult.Status, statusResult.Amount)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	return s.loadOrderDetail(ctx, updated)
}

func (s *Payments) ListAdminOrders(ctx context.Context, filter entity.OrderFilter, page, perPage int) (entity.OrderPage, error) {
	limit, offset, err := paymentsPagination(page, perPage)
	if err != nil {
		return entity.OrderPage{}, err
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Status != "" && !validOrderStatus(filter.Status) {
		return entity.OrderPage{}, ErrInvalidOrderInput
	}
	if (filter.UserID != nil && *filter.UserID <= 0) || (filter.PackageID != nil && *filter.PackageID <= 0) {
		return entity.OrderPage{}, ErrInvalidOrderInput
	}
	if err := s.repository.ExpirePendingOrders(ctx); err != nil {
		return entity.OrderPage{}, err
	}
	total, err := s.repository.CountAdminOrders(ctx, filter)
	if err != nil {
		return entity.OrderPage{}, err
	}
	items, err := s.repository.ListAdminOrders(ctx, filter, limit, offset)
	if err != nil {
		return entity.OrderPage{}, err
	}
	return entity.OrderPage{Items: items, Page: page, PerPage: perPage, Total: total, TotalPages: paymentsTotalPages(total, perPage)}, nil
}

func (s *Payments) GetAdminOrder(ctx context.Context, orderID int64) (entity.OrderDetail, error) {
	if orderID <= 0 {
		return entity.OrderDetail{}, repository.ErrOrderNotFound
	}
	if err := s.repository.ExpirePendingOrders(ctx); err != nil {
		return entity.OrderDetail{}, err
	}
	order, err := s.repository.GetOrder(ctx, orderID)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	detail, err := s.loadOrderDetail(ctx, order)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	webhooks, err := s.repository.ListPaymentWebhooks(ctx, order.OrderCode)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	detail.Webhooks = webhooks
	return detail, nil
}

func (s *Payments) loadOrderDetail(ctx context.Context, order entity.Order) (entity.OrderDetail, error) {
	entitlement, err := s.repository.GetEntitlementByOrderID(ctx, order.ID)
	if err != nil {
		return entity.OrderDetail{}, err
	}
	return entity.OrderDetail{Order: order, Entitlement: entitlement}, nil
}

func generateOrderCode(now time.Time) (string, error) {
	var letters [6]byte
	filled := 0
	buffer := make([]byte, 16)
	for filled < len(letters) {
		if _, err := rand.Read(buffer); err != nil {
			return "", err
		}
		for _, value := range buffer {
			if value >= 252 { // 252 is the largest multiple of 36 <= 256
				continue
			}
			letters[filled] = orderCodeAlphabet[int(value)%len(orderCodeAlphabet)]
			filled++
			if filled == len(letters) {
				break
			}
		}
	}
	return "MS-" + now.In(timezone.GMT7).Format("20060102") + "-" + string(letters[:]), nil
}

func paymentsPagination(page, perPage int) (int64, int64, error) {
	if page < 1 || perPage < 1 || perPage > 100 || int64(page-1) > math.MaxInt64/int64(perPage) {
		return 0, 0, ErrInvalidOrderPage
	}
	return int64(perPage), int64(page-1) * int64(perPage), nil
}

func paymentsTotalPages(total, perPage int) int {
	if total == 0 {
		return 0
	}
	return (total + perPage - 1) / perPage
}

func validOrderStatus(value string) bool {
	switch value {
	case "pending", "paid", "expired", "failed", "canceled":
		return true
	default:
		return false
	}
}

var _ PaymentsRepository = (*repository.Payments)(nil)
var _ PaymentGateway = (*payment.DOKU)(nil)
