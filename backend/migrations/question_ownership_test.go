package migrations

import (
	"strings"
	"testing"
)

func TestTryoutOwnedQuestionsMigration(t *testing.T) {
	contents, err := files.ReadFile("00007_tryout_owned_questions.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(contents)
	up, down, found := strings.Cut(sql, "-- +goose Down")
	if !found {
		t.Fatal("migration has no goose Down section")
	}

	for _, requirement := range []string{
		"ADD COLUMN tryout_id bigint REFERENCES tryouts(id) ON DELETE CASCADE",
		"ADD COLUMN order_index integer",
		"RAISE EXCEPTION 'cannot migrate question without exactly one tryout_questions row'",
		"UPDATE questions q",
		"FROM tryout_questions tq",
		"ALTER COLUMN tryout_id SET NOT NULL",
		"ALTER COLUMN order_index SET NOT NULL",
		"ADD CONSTRAINT questions_order_index_check CHECK (order_index >= 0)",
		"CREATE INDEX questions_tryout_order_idx ON questions (tryout_id, order_index)",
		"DROP TABLE tryout_questions",
	} {
		if !strings.Contains(up, requirement) {
			t.Fatalf("up migration missing %q", requirement)
		}
	}
	if !strings.Contains(up, "-- +goose StatementBegin\nDO $$") || !strings.Contains(up, "$$;\n-- +goose StatementEnd") {
		t.Fatal("up migration must group the PL/pgSQL ownership guard for Goose")
	}
	if strings.Index(up, "DO $$") > strings.Index(up, "UPDATE questions q") {
		t.Fatal("ownership guard must run before copying tryout_questions into questions")
	}
	if strings.Index(up, "ALTER COLUMN tryout_id SET NOT NULL") < strings.Index(up, "UPDATE questions q") ||
		strings.Index(up, "ALTER COLUMN order_index SET NOT NULL") < strings.Index(up, "UPDATE questions q") {
		t.Fatal("new question ownership columns must be populated before being made NOT NULL")
	}
	if strings.Index(up, "DROP TABLE tryout_questions") < strings.Index(up, "UPDATE questions q") {
		t.Fatal("tryout_questions must stay available until data has been copied")
	}

	downRequirements := []string{
		"CREATE TABLE tryout_questions",
		"tryout_id bigint NOT NULL REFERENCES tryouts(id) ON DELETE CASCADE",
		"question_id bigint NOT NULL REFERENCES questions(id) ON DELETE RESTRICT",
		"PRIMARY KEY (tryout_id, question_id)",
		"UNIQUE (tryout_id, order_index)",
		"CREATE INDEX tryout_questions_question_id_idx ON tryout_questions (question_id)",
		"INSERT INTO tryout_questions (tryout_id, question_id, order_index)",
		"SELECT tryout_id, id, order_index FROM questions",
		"DROP COLUMN tryout_id",
		"DROP COLUMN order_index",
	}
	for _, requirement := range downRequirements {
		if !strings.Contains(down, requirement) {
			t.Fatalf("down migration missing %q", requirement)
		}
	}
	if strings.Index(down, "INSERT INTO tryout_questions") < strings.Index(down, "CREATE TABLE tryout_questions") {
		t.Fatal("down migration must recreate tryout_questions before filling it")
	}
	if strings.Index(down, "DROP COLUMN tryout_id") < strings.Index(down, "INSERT INTO tryout_questions") {
		t.Fatal("down migration must copy ownership data before dropping question columns")
	}
}
