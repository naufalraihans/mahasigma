package repository

import (
	"context"
	"errors"
	"time"

	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/pdfjobs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	pdfToolSettingsSelectSQL = `
		SELECT id, base_url, model_name, api_key_ciphertext, updated_by, updated_at
		FROM pdf_tool_settings
		WHERE id = 1`
	pdfToolSettingsUpsertSQL = `
		INSERT INTO pdf_tool_settings (id, base_url, model_name, api_key_ciphertext, updated_by, updated_at)
		VALUES (1, $1, $2, $3, $4, now())
		ON CONFLICT (id) DO UPDATE
		SET base_url = EXCLUDED.base_url,
		    model_name = EXCLUDED.model_name,
		    api_key_ciphertext = EXCLUDED.api_key_ciphertext,
		    updated_by = EXCLUDED.updated_by,
		    updated_at = now()
		RETURNING id, base_url, model_name, api_key_ciphertext, updated_by, updated_at`
)

// PDFToolSettings persists the singleton encrypted vision provider settings.
// Encryption/decryption happens outside this repository.
type PDFToolSettingsRepo struct {
	pool *pgxpool.Pool
}

func NewPDFToolSettings(pool *pgxpool.Pool) *PDFToolSettingsRepo {
	return &PDFToolSettingsRepo{pool: pool}
}

var _ pdfjobs.SettingsRepository = (*PDFToolSettingsRepo)(nil)

// GetSettings returns the singleton row or pdfjobs.ErrSettingsNotFound.
func (r *PDFToolSettingsRepo) GetSettings(ctx context.Context) (entity.PDFToolSettings, error) {
	var settings entity.PDFToolSettings
	var id int16
	var updatedAt time.Time
	err := r.pool.QueryRow(ctx, pdfToolSettingsSelectSQL).Scan(
		&id, &settings.BaseURL, &settings.ModelName, &settings.APIKeyCiphertext, &settings.UpdatedBy, &updatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.PDFToolSettings{}, pdfjobs.ErrSettingsNotFound
	}
	if err != nil {
		return entity.PDFToolSettings{}, err
	}
	settings.UpdatedAt = updatedAt
	return settings, nil
}

// UpsertSettings inserts or replaces the singleton row (id = 1), refreshing
// updated_at and updated_by.
func (r *PDFToolSettingsRepo) UpsertSettings(ctx context.Context, baseURL, modelName, apiKeyCiphertext string, updatedBy *int64) (entity.PDFToolSettings, error) {
	var settings entity.PDFToolSettings
	var id int16
	var updatedAt time.Time
	err := r.pool.QueryRow(ctx, pdfToolSettingsUpsertSQL, baseURL, modelName, apiKeyCiphertext, updatedBy).Scan(
		&id, &settings.BaseURL, &settings.ModelName, &settings.APIKeyCiphertext, &settings.UpdatedBy, &updatedAt,
	)
	if err != nil {
		return entity.PDFToolSettings{}, err
	}
	settings.UpdatedAt = updatedAt
	return settings, nil
}
