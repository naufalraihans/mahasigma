package entity

import "time"

type Order struct {
	ID                  int64
	OrderCode           string
	UserID              int64
	PackageID           int64
	Amount              int
	Status              string
	PaymentToken        *string
	PaymentURL          *string
	PaidAt              *time.Time
	PaymentExpiresAt    *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
	PaymentRequestID    *string
	PaymentRequestBody  *string
	LastStatusCheckedAt *time.Time
	PackageSlug         string
	PackageName         string
}

type OrderDetail struct {
	Order       Order
	Entitlement *Entitlement
	Webhooks    []PaymentWebhook
}

type OrderCreateOutcome int

const (
	OrderCreateNew OrderCreateOutcome = iota
	OrderCreateReusedReady
	OrderCreateReusedRetry
)

type OrderFilter struct {
	Status    string
	UserID    *int64
	PackageID *int64
	Query     string
}

type OrderPage struct {
	Items      []Order
	Page       int
	PerPage    int
	Total      int
	TotalPages int
}
