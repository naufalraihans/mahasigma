-- +goose Up
-- Existing attempts are reconstructed from the question set currently assigned to
-- their tryout, plus any answered questions no longer present in that set. This
-- cannot recover historic edits or removed unanswered questions; all new attempts
-- receive a complete immutable snapshot when they start.
CREATE TABLE attempt_question_snapshots (
    attempt_id bigint NOT NULL REFERENCES tryout_attempts(id) ON DELETE CASCADE,
    question_id bigint NOT NULL,
    order_index integer NOT NULL,
    subtest text NOT NULL,
    type text NOT NULL CHECK (type IN ('single_choice', 'multi_choice', 'true_false', 'short_text')),
    stem text NOT NULL,
    explanation text,
    short_answer text,
    options jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(options) = 'array'),
    weight numeric(8, 4) NOT NULL DEFAULT 1 CHECK (weight > 0),
    PRIMARY KEY (attempt_id, question_id),
    UNIQUE (attempt_id, order_index)
);
CREATE INDEX attempt_question_snapshots_attempt_order_idx
    ON attempt_question_snapshots (attempt_id, order_index);

WITH legacy_questions AS (
    SELECT a.id AS attempt_id, tq.question_id, tq.order_index
    FROM tryout_attempts a
    JOIN tryout_questions tq ON tq.tryout_id = a.tryout_id
    UNION ALL
    SELECT aa.attempt_id, aa.question_id,
           (1000000000 + row_number() OVER (PARTITION BY aa.attempt_id ORDER BY aa.question_id))::integer AS order_index
    FROM attempt_answers aa
    JOIN tryout_attempts a ON a.id = aa.attempt_id
    WHERE NOT EXISTS (
        SELECT 1 FROM tryout_questions tq
        WHERE tq.tryout_id = a.tryout_id AND tq.question_id = aa.question_id
    )
),
legacy_snapshots AS (
    SELECT lq.attempt_id, lq.question_id, lq.order_index,
           q.subtest, q.type, q.stem, q.explanation, q.short_answer,
           COALESCE(
               jsonb_agg(jsonb_build_object(
                   'id', qo.id,
                   'label', qo.label,
                   'content', qo.content,
                   'is_correct', qo.is_correct,
                   'order_index', qo.order_index
               ) ORDER BY qo.order_index, qo.id) FILTER (WHERE qo.id IS NOT NULL),
               '[]'::jsonb
           ) AS options
    FROM legacy_questions lq
    JOIN questions q ON q.id = lq.question_id
    LEFT JOIN question_options qo ON qo.question_id = q.id
    GROUP BY lq.attempt_id, lq.question_id, lq.order_index,
             q.subtest, q.type, q.stem, q.explanation, q.short_answer
)
INSERT INTO attempt_question_snapshots
    (attempt_id, question_id, order_index, subtest, type, stem, explanation, short_answer, options, weight)
SELECT attempt_id, question_id, order_index, subtest, type, stem, explanation, short_answer, options, 1
FROM legacy_snapshots
ON CONFLICT (attempt_id, question_id) DO NOTHING;

UPDATE tryout_attempts a
SET total_questions = (
    SELECT count(*)::integer FROM attempt_question_snapshots s WHERE s.attempt_id = a.id
)
WHERE a.total_questions IS NULL;

ALTER TABLE attempt_answers DROP CONSTRAINT attempt_answers_question_id_fkey;
ALTER TABLE attempt_answers
    ADD CONSTRAINT attempt_answers_snapshot_fkey
    FOREIGN KEY (attempt_id, question_id)
    REFERENCES attempt_question_snapshots(attempt_id, question_id)
    ON DELETE CASCADE;

-- +goose Down
ALTER TABLE attempt_answers DROP CONSTRAINT attempt_answers_snapshot_fkey;
ALTER TABLE attempt_answers
    ADD CONSTRAINT attempt_answers_question_id_fkey
    FOREIGN KEY (question_id) REFERENCES questions(id) ON DELETE RESTRICT;
DROP TABLE attempt_question_snapshots;
