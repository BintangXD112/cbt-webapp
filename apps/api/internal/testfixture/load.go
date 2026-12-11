package testfixture

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AddLoadQuestions expands the synthetic examination to 30 questions with
// four options per generated question.
func AddLoadQuestions(ctx context.Context, pool *pgxpool.Pool, f Exam) error {
	_, err := pool.Exec(ctx, `WITH added AS (
    INSERT INTO questions(bank_id,question_type,content,points)
    SELECT q.bank_id,'single_choice',jsonb_build_object('text','Load question '||n),1
    FROM questions q CROSS JOIN generate_series(1,28) AS n WHERE q.id=$2::uuid
    RETURNING id
), options AS (
    INSERT INTO question_options(question_id,content,is_correct,position)
    SELECT id,jsonb_build_object('text','Option '||n),n=1,n FROM added CROSS JOIN generate_series(1,4) AS n
)
INSERT INTO exam_questions(exam_id,question_id,position,points)
SELECT $1::uuid,id,(row_number() OVER (ORDER BY id))+2,1 FROM added`, f.ID, f.MCQ)
	return err
}
