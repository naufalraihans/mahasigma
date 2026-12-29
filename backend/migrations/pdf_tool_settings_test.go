package migrations

import (
	"strings"
	"testing"
)

func TestPDFToolSettingsMigration(t *testing.T) {
	contents, err := files.ReadFile("00011_pdf_tool_settings.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(contents)
	up, down, found := strings.Cut(sql, "-- +goose Down")
	if !found {
		t.Fatal("migration has no goose Down section")
	}

	upRequirements := []string{
		"CREATE TABLE pdf_tool_settings",
		"id smallint PRIMARY KEY CHECK (id = 1)",
		"base_url text NOT NULL",
		"model_name text NOT NULL",
		"api_key_ciphertext text NOT NULL",
		"updated_by bigint REFERENCES users(id) ON DELETE SET NULL",
		"updated_at timestamptz NOT NULL DEFAULT now()",
	}
	for _, requirement := range upRequirements {
		if !strings.Contains(up, requirement) {
			t.Fatalf("up migration missing %q", requirement)
		}
	}

	// Plaintext key and provider URL/credential columns beyond the encrypted
	// ciphertext must never exist in this table.
	for _, forbidden := range []string{"api_key text", "api_key_plaintext", "api_key_encrypted", "plaintext"} {
		if strings.Contains(strings.ToLower(up), forbidden) {
			t.Fatalf("up migration must not contain %q", forbidden)
		}
	}
	if strings.Contains(strings.ToLower(up), "api_key ") && !strings.Contains(up, "api_key_ciphertext") {
		t.Fatal("up migration must store only api_key_ciphertext")
	}

	if !strings.Contains(down, "DROP TABLE IF EXISTS pdf_tool_settings") {
		t.Fatal("down migration must drop pdf_tool_settings")
	}
}
