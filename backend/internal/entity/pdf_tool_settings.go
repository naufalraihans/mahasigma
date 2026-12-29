package entity

import "time"

// PDFToolSettings is the singleton admin-managed vision provider configuration.
// APIKeyCiphertext holds AES-GCM ciphertext only; the plaintext key is never
// stored or logged.
type PDFToolSettings struct {
	BaseURL          string
	ModelName        string
	APIKeyCiphertext string
	UpdatedBy        *int64
	UpdatedAt        time.Time
}
