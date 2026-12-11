-- +goose Up
ALTER TABLE exams ADD COLUMN require_fullscreen boolean NOT NULL DEFAULT false;
ALTER TABLE exams ADD COLUMN log_focus_changes boolean NOT NULL DEFAULT true;
ALTER TABLE exams ADD COLUMN log_clipboard boolean NOT NULL DEFAULT false;
ALTER TABLE exams ADD COLUMN access_code_hash bytea;
CREATE TABLE exam_class_assignments (
    exam_id uuid NOT NULL REFERENCES exams(id) ON DELETE CASCADE,
    class_id uuid NOT NULL REFERENCES classes(id) ON DELETE CASCADE,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (exam_id, class_id)
);
CREATE INDEX exam_assignments_student_idx ON exam_assignments(student_id, exam_id);
CREATE INDEX exam_class_assignments_class_idx ON exam_class_assignments(class_id, exam_id);
CREATE INDEX exams_schedule_status_idx ON exams(status, starts_at, ends_at);

-- +goose Down
DROP INDEX IF EXISTS exams_schedule_status_idx;
DROP INDEX IF EXISTS exam_class_assignments_class_idx;
DROP INDEX IF EXISTS exam_assignments_student_idx;
DROP TABLE IF EXISTS exam_class_assignments;
ALTER TABLE exams DROP COLUMN IF EXISTS access_code_hash;
ALTER TABLE exams DROP COLUMN IF EXISTS log_clipboard;
ALTER TABLE exams DROP COLUMN IF EXISTS log_focus_changes;
ALTER TABLE exams DROP COLUMN IF EXISTS require_fullscreen;
