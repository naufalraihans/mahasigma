package repository

import (
	"strings"
	"testing"

	"mahasigma/backend/internal/pdfjobs"
)

func TestPDFToolSettingsQueries(t *testing.T) {
	if !strings.Contains(pdfToolSettingsSelectSQL, "FROM pdf_tool_settings") || !strings.Contains(pdfToolSettingsSelectSQL, "WHERE id = 1") {
		t.Fatalf("select query must target the singleton settings row: %s", pdfToolSettingsSelectSQL)
	}
	for _, fragment := range []string{
		"INSERT INTO pdf_tool_settings",
		"VALUES (1,",
		"ON CONFLICT (id) DO UPDATE",
		"api_key_ciphertext = EXCLUDED.api_key_ciphertext",
		"updated_by = EXCLUDED.updated_by",
		"updated_at = now()",
	} {
		if !strings.Contains(pdfToolSettingsUpsertSQL, fragment) {
			t.Errorf("upsert query missing %q", fragment)
		}
	}
	// Repository must accept ciphertext only; no plaintext key column exists.
	if strings.Contains(pdfToolSettingsUpsertSQL, "api_key_plaintext") {
		t.Error("upsert query must not reference plaintext key columns")
	}
	var _ pdfjobs.SettingsRepository = (*PDFToolSettingsRepo)(nil)
}
