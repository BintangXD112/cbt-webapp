-- +goose Up
ALTER TABLE attempt_questions ADD COLUMN marked_for_review boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE attempt_questions DROP COLUMN IF EXISTS marked_for_review;
