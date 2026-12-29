package migrations

import (
	"strings"
	"testing"
)

func TestRemoveQuestionDifficultyMigration(t *testing.T) {
	contents, err := files.ReadFile("00009_remove_question_difficulty.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(contents)
	up, down, found := strings.Cut(sql, "-- +goose Down")
	if !found {
		t.Fatal("migration has no goose Down section")
	}

	upRequirements := []string{
		"DROP CONSTRAINT IF EXISTS questions_difficulty_check",
		"DROP COLUMN IF EXISTS difficulty",
	}
	for _, requirement := range upRequirements {
		if !strings.Contains(up, requirement) {
			t.Fatalf("up migration missing %q", requirement)
		}
	}
	if strings.Index(up, "DROP CONSTRAINT IF EXISTS questions_difficulty_check") > strings.Index(up, "DROP COLUMN IF EXISTS difficulty") {
		t.Fatal("up migration must drop the difficulty check constraint before the column")
	}

	downRequirements := []string{
		"ADD COLUMN IF NOT EXISTS difficulty text",
		"CHECK (difficulty IN ('easy', 'medium', 'hard'))",
		"difficulty values are not restored",
	}
	for _, requirement := range downRequirements {
		if !strings.Contains(down, requirement) {
			t.Fatalf("down migration missing %q", requirement)
		}
	}
}
