package repository

import (
	"errors"

	"mahasigma/backend/internal/entity"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrOrderNotFound              = errors.New("order not found")
	ErrOrderPackageNotFound       = errors.New("order package not found")
	ErrOrderAlreadyEntitled       = errors.New("user already has an active entitlement for package")
	ErrOrderZeroPrice             = errors.New("package has no payable price")
	ErrOrderUserNotFound          = errors.New("order user not found")
	ErrEntitlementNotFound        = errors.New("entitlement not found")
	ErrEntitlementConflict        = errors.New("entitlement already active")
	ErrEntitlementUserNotFound    = errors.New("entitlement user not found")
	ErrEntitlementPackageNotFound = errors.New("entitlement package not found")
)

type Payments struct {
	pool *pgxpool.Pool
}

func NewPayments(pool *pgxpool.Pool) *Payments {
	return &Payments{pool: pool}
}

// OrderPrepareParams carries the usecase-owned random generation and DOKU
// request-building callbacks into the serialized order-preparation transaction.
type OrderPrepareParams struct {
	UserID              int64
	PackageID           int64
	ExpiryHours         int
	GenerateCode        func() (string, error)
	BuildPaymentRequest func(orderCode string, amount int, email string) (requestID string, rawBody string, err error)
}

const orderSelectColumns = `o.id, o.order_code, o.user_id, o.package_id, o.amount, o.status,
	o.payment_token, o.payment_url, o.paid_at, o.payment_expires_at, o.created_at, o.updated_at,
	o.payment_request_id, o.payment_request_body, o.last_status_checked_at, p.slug, p.name`

type paymentsRowScanner interface {
	Scan(...any) error
}

func scanOrder(row paymentsRowScanner) (entity.Order, error) {
	var item entity.Order
	err := row.Scan(
		&item.ID, &item.OrderCode, &item.UserID, &item.PackageID, &item.Amount, &item.Status,
		&item.PaymentToken, &item.PaymentURL, &item.PaidAt, &item.PaymentExpiresAt,
		&item.CreatedAt, &item.UpdatedAt, &item.PaymentRequestID, &item.PaymentRequestBody,
		&item.LastStatusCheckedAt, &item.PackageSlug, &item.PackageName,
	)
	return item, err
}

func scanEntitlement(row paymentsRowScanner) (entity.Entitlement, error) {
	var item entity.Entitlement
	err := row.Scan(
		&item.ID, &item.UserID, &item.PackageID, &item.OrderID,
		&item.GrantedAt, &item.ExpiresAt, &item.RevokedAt,
	)
	return item, err
}
