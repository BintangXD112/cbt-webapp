-- +goose Up
ALTER TABLE exams ADD COLUMN results_published_at timestamptz;
CREATE TABLE grading_record_revisions (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    grading_record_id uuid NOT NULL REFERENCES grading_records(id) ON DELETE CASCADE,
    grader_id uuid REFERENCES users(id) ON DELETE SET NULL,
    old_points numeric(8,2) NOT NULL,
    old_feedback text NOT NULL,
    new_points numeric(8,2) NOT NULL,
    new_feedback text NOT NULL,
    finalized boolean NOT NULL,
    changed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX grading_revisions_record_idx ON grading_record_revisions(grading_record_id,changed_at DESC);
CREATE INDEX attempts_exam_status_idx ON exam_attempts(exam_id,status,submitted_at);

-- +goose Down
DROP INDEX IF EXISTS attempts_exam_status_idx;
DROP INDEX IF EXISTS grading_revisions_record_idx;
DROP TABLE IF EXISTS grading_record_revisions;
ALTER TABLE exams DROP COLUMN IF EXISTS results_published_at;
