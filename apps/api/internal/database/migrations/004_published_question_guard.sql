-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION prevent_published_question_edit() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    target_question_id uuid;
BEGIN
    IF TG_TABLE_NAME = 'questions' THEN
        target_question_id := OLD.id;
    ELSE
        target_question_id := OLD.question_id;
    END IF;
    IF EXISTS (
        SELECT 1 FROM exam_questions eq
        JOIN exams e ON e.id = eq.exam_id
        WHERE eq.question_id = target_question_id
          AND e.status NOT IN ('draft', 'cancelled')
    ) THEN
        RAISE EXCEPTION 'question is part of a published examination'
            USING ERRCODE = '55000';
    END IF;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER questions_guard_published_edit
    BEFORE UPDATE OR DELETE ON questions
    FOR EACH ROW EXECUTE FUNCTION prevent_published_question_edit();
CREATE TRIGGER question_options_guard_published_edit
    BEFORE UPDATE OR DELETE ON question_options
    FOR EACH ROW EXECUTE FUNCTION prevent_published_question_edit();

-- +goose Down
DROP TRIGGER IF EXISTS question_options_guard_published_edit ON question_options;
DROP TRIGGER IF EXISTS questions_guard_published_edit ON questions;
DROP FUNCTION IF EXISTS prevent_published_question_edit();
