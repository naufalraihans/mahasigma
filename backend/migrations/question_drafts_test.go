package migrations

import (
	"strings"
	"testing"
)

func TestQuestionDraftMigrationPreservesExistingRowsAsReady(t *testing.T) {
	contents, err := files.ReadFile("00006_f6_question_drafts.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(contents)
	up, down, found := strings.Cut(sql, "-- +goose Down")
	if !found {
		t.Fatal("migration has no goose Down section")
	}
	if !strings.Contains(up, "ADD COLUMN status text NOT NULL DEFAULT 'ready'") {
		t.Fatal("migration must assign existing questions the ready default")
	}
	if strings.Contains(up, "UPDATE questions") {
		t.Fatal("migration must not rewrite question content or existing rows")
	}
	if !strings.Contains(up, "status = 'draft'\n        OR ((type IN ('short_text', 'true_false')) = (short_answer IS NOT NULL))") {
		t.Fatal("migration must keep the legacy answer constraint for ready questions")
	}
	if !strings.Contains(down, "cannot remove question draft status while draft questions exist") {
		t.Fatal("down migration must refuse to erase persistent draft state")
	}
	if !strings.Contains(down, "-- +goose StatementBegin\nDO $$") || !strings.Contains(down, "$$;\n-- +goose StatementEnd") {
		t.Fatal("down migration must group the PL/pgSQL draft guard for Goose")
	}
}
