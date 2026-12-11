// Package testfixture seeds synthetic exam data for disposable test databases.
package testfixture

import (
	"context"
	"fmt"

	"cbt-platform/apps/api/internal/platform/security"
	"github.com/jackc/pgx/v5/pgxpool"
)

const Password = "Synthetic-test-pass-42!"

type Exam struct {
	ID, Subject, Owner, OtherTeacher, Admin, MCQ, Correct, Wrong, Essay string
	Students                                                            []string
}

func Seed(ctx context.Context, pool *pgxpool.Pool, students int) (Exam, error) {
	var f Exam
	hash, err := security.HashPassword(Password)
	if err != nil {
		return f, err
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return f, err
	}
	defer tx.Rollback(ctx)
	var seedErr error
	id := func(sql string, args ...any) string {
		var v string
		if seedErr == nil {
			if err := tx.QueryRow(ctx, sql, args...).Scan(&v); err != nil {
				seedErr = fmt.Errorf("seed query %q: %w", sql, err)
			}
		}
		return v
	}
	exec := func(sql string, args ...any) {
		if seedErr == nil {
			if _, err := tx.Exec(ctx, sql, args...); err != nil {
				seedErr = fmt.Errorf("seed statement %q: %w", sql, err)
			}
		}
	}
	user := func(name, role string) string {
		uid := id(`INSERT INTO users(username,full_name,password_hash) VALUES($1,$1,$2) RETURNING id::text`, name, hash)
		exec(`INSERT INTO user_roles(user_id,role_id) SELECT $1::uuid,id FROM roles WHERE name=$2`, uid, role)
		return uid
	}
	f.Owner = user("fixture-owner", "teacher")
	f.OtherTeacher = user("fixture-teacher", "teacher")
	f.Admin = user("fixture-admin", "admin")
	f.Subject = id(`INSERT INTO subjects(name) VALUES('Fixture subject') RETURNING id::text`)
	bank := id(`INSERT INTO question_banks(subject_id,owner_id,name) VALUES($1::uuid,$2::uuid,'Fixture bank') RETURNING id::text`, f.Subject, f.Owner)
	f.MCQ = id(`INSERT INTO questions(bank_id,question_type,content,points) VALUES($1::uuid,'single_choice','{"text":"Fixture choice"}',2) RETURNING id::text`, bank)
	f.Essay = id(`INSERT INTO questions(bank_id,question_type,content,points) VALUES($1::uuid,'essay','{"text":"Fixture essay"}',5) RETURNING id::text`, bank)
	f.Correct = id(`INSERT INTO question_options(question_id,content,is_correct,position) VALUES($1::uuid,'{"text":"Fixture correct"}',true,1) RETURNING id::text`, f.MCQ)
	f.Wrong = id(`INSERT INTO question_options(question_id,content,is_correct,position) VALUES($1::uuid,'{"text":"Fixture distractor"}',false,2) RETURNING id::text`, f.MCQ)
	f.ID = id(`INSERT INTO exams(subject_id,owner_id,title,status,starts_at,ends_at,duration_minutes,max_attempts,randomize_questions,randomize_options,published_at)
VALUES($1::uuid,$2::uuid,'Fixture examination','active',now()-interval '1 minute',now()+interval '20 minutes',30,1,true,true,now()) RETURNING id::text`, f.Subject, f.Owner)
	exec(`INSERT INTO exam_questions(exam_id,question_id,position,points) VALUES($1::uuid,$2::uuid,1,2),($1::uuid,$3::uuid,2,5)`, f.ID, f.MCQ, f.Essay)
	for i := 1; i <= students; i++ {
		student := user(StudentUsername(i), "student")
		f.Students = append(f.Students, student)
		exec(`INSERT INTO exam_assignments(exam_id,student_id) VALUES($1::uuid,$2::uuid)`, f.ID, student)
	}
	if seedErr != nil {
		return f, seedErr
	}
	return f, tx.Commit(ctx)
}

func StudentUsername(i int) string {
	return fmt.Sprintf("fixture-student-%03d", i)
}
