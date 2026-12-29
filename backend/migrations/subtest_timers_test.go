package migrations

import (
	"strings"
	"testing"
)

func TestSubtestTimersMigration(t *testing.T) {
	contents, err := files.ReadFile("00008_f4_subtest_timers.sql")
	if err != nil {
		t.Fatal(err)
	}
	sql := string(contents)
	up, down, found := strings.Cut(sql, "-- +goose Down")
	if !found {
		t.Fatal("migration has no goose Down section")
	}

	upRequirements := []string{
		"CREATE TABLE tryout_subtests",
		"tryout_id bigint NOT NULL REFERENCES tryouts(id) ON DELETE CASCADE",
		"name text NOT NULL CHECK (btrim(name) <> '' AND char_length(name) <= 100)",
		"duration_minutes integer NOT NULL CHECK (duration_minutes >= 1)",
		"order_index integer NOT NULL CHECK (order_index >= 0)",
		"UNIQUE (tryout_id, name)",
		"UNIQUE (tryout_id, order_index)",
		"CREATE TABLE attempt_subtests",
		"attempt_id bigint NOT NULL REFERENCES tryout_attempts(id) ON DELETE CASCADE",
		"subtest text NOT NULL",
		"status text NOT NULL DEFAULT 'pending'",
		"CHECK (status IN ('pending', 'in_progress', 'completed', 'expired'))",
		"started_at timestamptz",
		"expires_at timestamptz",
		"ended_at timestamptz",
		"UNIQUE (attempt_id, subtest)",
		"UNIQUE (attempt_id, order_index)",
		"CREATE UNIQUE INDEX attempt_subtests_one_in_progress_uidx",
		"ON attempt_subtests (attempt_id) WHERE status = 'in_progress'",
		"ALTER TABLE tryout_attempts ALTER COLUMN expires_at DROP NOT NULL",
	}
	for _, requirement := range upRequirements {
		if !strings.Contains(up, requirement) {
			t.Fatalf("up migration missing %q", requirement)
		}
	}
	if strings.Index(up, "CREATE TABLE tryout_subtests") > strings.Index(up, "CREATE TABLE attempt_subtests") {
		t.Fatal("tryout_subtests must be created before attempt_subtests")
	}

	downRequirements := []string{
		"-- +goose StatementBegin\nDO $$",
		"$$;\n-- +goose StatementEnd",
		"cannot roll back subtest timing while tryout_subtests or attempt_subtests rows exist",
		"cannot restore non-null attempt expiry while subtest-mode attempts exist",
		"DROP TABLE attempt_subtests",
		"DROP TABLE tryout_subtests",
		"ALTER TABLE tryout_attempts ALTER COLUMN expires_at SET NOT NULL",
	}
	for _, requirement := range downRequirements {
		if !strings.Contains(down, requirement) {
			t.Fatalf("down migration missing %q", requirement)
		}
	}
	guard := strings.Index(down, "cannot roll back subtest timing")
	for _, guarded := range []string{"DROP TABLE attempt_subtests", "DROP TABLE tryout_subtests", "ALTER COLUMN expires_at SET NOT NULL"} {
		if strings.Index(down, guarded) < guard {
			t.Fatalf("down migration must guard %q before executing it", guarded)
		}
	}
	if strings.Index(down, "DROP TABLE attempt_subtests") > strings.Index(down, "DROP TABLE tryout_subtests") {
		t.Fatal("attempt_subtests must be dropped before tryout_subtests")
	}
}
