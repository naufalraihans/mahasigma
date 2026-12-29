-- +goose Up
-- Every question now belongs to exactly one tryout and carries its position
-- inside that tryout. Existing deployments have no question rows, but the
-- guard below still refuses to guess if a question is shared across tryouts or
-- left unassigned in the legacy global bank.
ALTER TABLE questions
    ADD COLUMN tryout_id bigint REFERENCES tryouts(id) ON DELETE CASCADE,
    ADD COLUMN order_index integer;

-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM questions q
        WHERE (SELECT count(*) FROM tryout_questions tq WHERE tq.question_id = q.id) <> 1
    ) THEN
        RAISE EXCEPTION 'cannot migrate question without exactly one tryout_questions row';
    END IF;
END
$$;
-- +goose StatementEnd

UPDATE questions q
SET tryout_id = tq.tryout_id,
    order_index = tq.order_index
FROM tryout_questions tq
WHERE tq.question_id = q.id;

ALTER TABLE questions
    ALTER COLUMN tryout_id SET NOT NULL,
    ALTER COLUMN order_index SET NOT NULL;
ALTER TABLE questions
    ADD CONSTRAINT questions_order_index_check CHECK (order_index >= 0);

CREATE INDEX questions_tryout_order_idx ON questions (tryout_id, order_index);

DROP TABLE tryout_questions;

-- +goose Down
-- Recreate the old junction table so earlier migrations and application
-- versions can keep expecting tryout_questions after a rollback.
CREATE TABLE tryout_questions (
    tryout_id bigint NOT NULL REFERENCES tryouts(id) ON DELETE CASCADE,
    question_id bigint NOT NULL REFERENCES questions(id) ON DELETE RESTRICT,
    order_index integer NOT NULL,
    PRIMARY KEY (tryout_id, question_id),
    UNIQUE (tryout_id, order_index)
);
CREATE INDEX tryout_questions_question_id_idx ON tryout_questions (question_id);
INSERT INTO tryout_questions (tryout_id, question_id, order_index)
SELECT tryout_id, id, order_index FROM questions;

DROP INDEX questions_tryout_order_idx;
ALTER TABLE questions DROP CONSTRAINT questions_order_index_check;
ALTER TABLE questions
    DROP COLUMN tryout_id,
    DROP COLUMN order_index;
