package entity

import "time"

type PaymentWebhook struct {
	ID                int64
	Provider          string
	OrderCode         string
	TransactionStatus *string
	RawBody           []byte
	ProcessedAt       time.Time
	CreatedAt         time.Time
}
