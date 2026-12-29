-- +goose Up
-- Difficulty is removed from question management end to end. Dropping the
-- column also removes its inline CHECK constraint and any index that depends
-- on it; the named constraint is dropped explicitly for older schemas.
ALTER TABLE questions
    DROP CONSTRAINT IF EXISTS questions_difficulty_check;
ALTER TABLE questions
    DROP COLUMN IF EXISTS difficulty;

-- +goose Down
-- Restore the previous nullable column and value constraint. Historical
-- difficulty values are not restored; existing rows are left NULL.
ALTER TABLE questions
    ADD COLUMN IF NOT EXISTS difficulty text
        CHECK (difficulty IN ('easy', 'medium', 'hard'));
