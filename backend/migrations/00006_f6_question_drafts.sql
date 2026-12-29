-- +goose Up
-- Question rows created from staged/imported material may be incomplete. Existing
-- rows are explicitly ready so this migration does not change their behavior.
ALTER TABLE questions
    ADD COLUMN status text NOT NULL DEFAULT 'ready'
        CHECK (status IN ('draft', 'ready'));

-- The original check requires an answer for true_false/short_text. Keep that
-- invariant for ready questions while allowing an explicit draft to be saved.
ALTER TABLE questions DROP CONSTRAINT IF EXISTS questions_check;
ALTER TABLE questions
    ADD CONSTRAINT questions_content_check CHECK (
        status = 'draft'
        OR ((type IN ('short_text', 'true_false')) = (short_answer IS NOT NULL))
    );

CREATE INDEX questions_status_idx ON questions (status);

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM questions WHERE status = 'draft') THEN
        RAISE EXCEPTION 'cannot remove question draft status while draft questions exist';
    END IF;
END
$$;
-- +goose StatementEnd
DROP INDEX questions_status_idx;
ALTER TABLE questions DROP CONSTRAINT IF EXISTS questions_content_check;
ALTER TABLE questions
    ADD CONSTRAINT questions_check CHECK (
        (type IN ('short_text', 'true_false')) = (short_answer IS NOT NULL)
    );
ALTER TABLE questions DROP COLUMN status;
