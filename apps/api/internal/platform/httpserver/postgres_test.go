package httpserver_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"cbt-platform/apps/api/internal/config"
	"cbt-platform/apps/api/internal/jobs"
	"cbt-platform/apps/api/internal/platform/httpserver"
	"cbt-platform/apps/api/internal/testfixture"
)

type testSession struct {
	cookies []*http.Cookie
	csrf    string
}

const browserOrigin = "https://cbt.example.test"

type apiResponse struct {
	status  int
	body    []byte
	cookies []*http.Cookie
}

func request(app http.Handler, session testSession, method, path, body string) apiResponse {
	req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
	req.Header.Set("Origin", browserOrigin)
	if body != "" {
		mediaType := "application/json"
		if strings.Contains(path, "/import.csv") {
			mediaType = "text/csv; charset=utf-8"
		}
		req.Header.Set("Content-Type", mediaType)
	}
	for _, cookie := range session.cookies {
		req.AddCookie(cookie)
	}
	if session.csrf != "" {
		req.Header.Set("X-CSRF-Token", session.csrf)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, req)
	return apiResponse{w.Code, w.Body.Bytes(), w.Result().Cookies()}
}

func (r apiResponse) want(t *testing.T, status int) apiResponse {
	t.Helper()
	if r.status != status {
		t.Fatalf("HTTP %d, want %d: %s", r.status, status, r.body)
	}
	return r
}

func data[T any](t *testing.T, r apiResponse) T {
	t.Helper()
	var envelope struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(r.body, &envelope); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
	return envelope.Data
}

func login(t *testing.T, app http.Handler, username string) testSession {
	t.Helper()
	r := request(app, testSession{}, "POST", "/auth/login", fmt.Sprintf(`{"username":%q,"password":%q}`, username, testfixture.Password)).want(t, 200)
	p := data[struct {
		CSRF string `json:"csrf_token"`
	}](t, r)
	if len(r.cookies) != 2 || p.CSRF == "" {
		t.Fatalf("login returned incomplete session")
	}
	for _, cookie := range r.cookies {
		if !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Domain != "" ||
			(cookie.Name == "cbt_session" && !cookie.HttpOnly) {
			t.Fatalf("unexpected cookie policy for %s", cookie.Name)
		}
	}
	return testSession{r.cookies, p.CSRF}
}

type attempt struct {
	ID         string           `json:"id"`
	Status     string           `json:"status"`
	StartedAt  time.Time        `json:"started_at"`
	Deadline   time.Time        `json:"deadline_at"`
	ServerTime time.Time        `json:"server_time"`
	Questions  []map[string]any `json:"questions"`
	Answers    []struct {
		Question string            `json:"question_id"`
		Version  int64             `json:"version"`
		Answer   map[string]string `json:"answer"`
	} `json:"answers"`
}

func TestPostgresExamWorkflow(t *testing.T) {
	dsn := os.Getenv("CBT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set CBT_TEST_DATABASE_URL to a disposable PostgreSQL database")
	}
	ctx := t.Context()
	pool, cleanup, err := testfixture.Open(ctx, dsn, 12)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	f, err := testfixture.Seed(ctx, pool, 2)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Environment: "production", WebOrigin: browserOrigin, SessionTTL: time.Hour}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	app := httpserver.New(pool, cfg, logger)
	replica := httpserver.New(pool, cfg, logger)
	s1 := login(t, app, testfixture.StudentUsername(1))
	s2 := login(t, app, testfixture.StudentUsername(2))
	owner := login(t, app, "fixture-owner")
	teacher := login(t, app, "fixture-teacher")
	admin := login(t, app, "fixture-admin")
	request(app, testSession{}, "GET", "/student/exams", "").want(t, 401)
	request(app, s1, "GET", "/users", "").want(t, 403)
	request(app, teacher, "POST", "/exams/"+f.ID+"/attempts", "").want(t, 403)
	request(app, testSession{cookies: s1.cookies}, "POST", "/exams/"+f.ID+"/attempts", "").want(t, 403)

	startPath := "/exams/" + f.ID + "/attempts"
	const racers = 8
	starts := make(chan apiResponse, racers)
	gate := make(chan struct{})
	for i := 0; i < racers; i++ {
		go func(i int) {
			<-gate
			router, path := app, startPath
			if i%2 == 1 {
				router, path = replica, "/exams/"+strings.ToUpper(f.ID)+"/attempts"
			}
			starts <- request(router, s1, "POST", path, "")
		}(i)
	}
	close(gate)
	var started attempt
	created := 0
	responses := make([]apiResponse, 0, racers)
	for i := 0; i < racers; i++ {
		r := <-starts
		if r.status == 201 {
			created++
			started = data[attempt](t, r)
		} else {
			r.want(t, 200)
		}
		responses = append(responses, r)
	}
	if created != 1 || started.ID == "" || len(started.Questions) != 2 {
		t.Fatalf("starts created=%d, attempt=%+v", created, started)
	}
	for _, r := range responses {
		a := data[attempt](t, r)
		if a.ID != started.ID || !reflect.DeepEqual(a.Questions, started.Questions) {
			t.Fatalf("start replay changed attempt or randomized order: %s", r.body)
		}
		if bytes.Contains(r.body, []byte("is_correct")) {
			t.Fatal("student response exposed answer key")
		}
	}
	var rows int
	var objectiveScore float64
	var examEnd time.Time
	if err := pool.QueryRow(ctx, `SELECT ends_at,(SELECT count(*)::int FROM exam_attempts WHERE exam_id=e.id) FROM exams e WHERE id=$1::uuid`, f.ID).Scan(&examEnd, &rows); err != nil || rows != 1 ||
		!started.Deadline.Equal(examEnd) || !started.StartedAt.Equal(started.ServerTime) {
		t.Fatalf("invalid persisted deadline or row count: %v, rows=%d, exam end=%v, attempt=%+v", err, rows, examEnd, started)
	}
	path := "/attempts/" + started.ID
	request(app, s2, "GET", path, "").want(t, 404)
	request(app, s2, "POST", path+"/submit", "").want(t, 404)
	request(app, teacher, "GET", "/grading"+path, "").want(t, 404)
	request(app, owner, "GET", "/grading"+path, "").want(t, 404)
	request(app, s1, "GET", "/results/"+started.ID, "").want(t, 404)

	answerPath := path + "/answers/" + f.MCQ
	answer := func(version int, option string) string {
		return fmt.Sprintf(`{"answer":{"option_id":%q},"version":%d}`, option, version)
	}
	request(app, s1, "PUT", answerPath, answer(2, f.Correct)).want(t, 200)
	request(app, s1, "PUT", answerPath, answer(1, f.Wrong)).want(t, 409)
	request(app, s1, "PUT", answerPath, answer(2, f.Wrong)).want(t, 409)
	request(app, s1, "PUT", answerPath, answer(2, f.Correct)).want(t, 200)
	saves := make(chan apiResponse, racers)
	saveGate := make(chan struct{})
	for i := 3; i < 3+racers; i++ {
		go func(version int) {
			<-saveGate
			option := f.Wrong
			if version == 2+racers {
				option = f.Correct
			}
			saves <- request(replica, s1, "PUT", answerPath, answer(version, option))
		}(i)
	}
	close(saveGate)
	for i := 0; i < racers; i++ {
		r := <-saves
		if r.status != 200 {
			r.want(t, 409)
		}
	}
	request(app, s1, "PUT", path+"/questions/"+f.MCQ+"/review", `{"marked_for_review":true}`).want(t, 200)
	resume := data[attempt](t, request(replica, s1, "GET", path, "").want(t, 200))
	if !resume.Deadline.Equal(started.Deadline) || len(resume.Answers) != 1 ||
		resume.Answers[0].Version != 2+racers || resume.Answers[0].Answer["option_id"] != f.Correct {
		t.Fatalf("resume lost current answer or deadline: %+v", resume)
	}
	request(app, s1, "PUT", path+"/answers/"+f.Essay, `{"answer":{"text":"Integration essay answer"},"version":1}`).want(t, 200)
	submits := make(chan apiResponse, racers)
	for i := 0; i < racers; i++ {
		go func() { submits <- request(app, s1, "POST", path+"/submit", "") }()
	}
	var submission []byte
	for i := 0; i < racers; i++ {
		r := (<-submits).want(t, 200)
		score := data[struct {
			Score  float64
			Status string
		}](t, r)
		if bytes.Contains(r.body, []byte(`"score"`)) || score.Status != "submitted" || (submission != nil && !bytes.Equal(submission, r.body)) {
			t.Fatalf("submission replay or MCQ score differs: %s", r.body)
		}
		submission = r.body
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::int,coalesce(sum(points_awarded),0) FROM grading_records WHERE attempt_id=$1::uuid`, started.ID).Scan(&rows, &objectiveScore); err != nil || rows != 1 || objectiveScore != 2 {
		t.Fatalf("expected one objective grade, got %d: %v", rows, err)
	}
	late := data[attempt](t, request(app, s2, "POST", startPath, "").want(t, 201))
	lock, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Rollback(ctx)
	if _, err = lock.Exec(ctx, `SELECT id FROM exam_attempts WHERE id=$1::uuid FOR UPDATE`, late.ID); err != nil {
		t.Fatal(err)
	}
	result := make(chan apiResponse, 1)
	go func() { result <- request(app, s2, "POST", "/attempts/"+late.ID+"/submit", "") }()
	waitUntil := time.Now().Add(5 * time.Second)
	for {
		var waiting bool
		if err = pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE application_name=current_setting('application_name') AND wait_event_type='Lock' AND query LIKE 'SELECT a.status,a.deadline_at,a.submitted_at%')`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(waitUntil) {
			t.Fatal("submit did not reach the held attempt lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err = lock.Exec(ctx, `UPDATE exam_attempts SET deadline_at=clock_timestamp() WHERE id=$1::uuid`, late.ID); err != nil {
		t.Fatal(err)
	}
	if err = lock.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := (<-result).want(t, 200); !bytes.Contains(r.body, []byte(`"status":"expired"`)) {
		t.Fatalf("submission after lock wait passed deadline: %s", r.body)
	}
	request(app, s2, "PUT", "/attempts/"+late.ID+"/answers/"+f.MCQ, answer(1, f.Correct)).want(t, 409)

	exam := "/exams/" + f.ID
	if _, err = pool.Exec(ctx, `UPDATE exams SET status='scheduled',ends_at=clock_timestamp() WHERE id=$1::uuid`, f.ID); err != nil {
		t.Fatal(err)
	}
	if err = jobs.Process(ctx, pool); err != nil {
		t.Fatal(err)
	}
	publish := exam + "/results/publish"
	request(app, s1, "POST", publish, "").want(t, 403)
	request(app, teacher, "POST", publish, "").want(t, 404)
	request(app, owner, "POST", publish, "").want(t, 409)
	if r := request(app, owner, "GET", "/grading"+path, "").want(t, 200); !bytes.Contains(r.body, []byte("Integration essay answer")) {
		t.Fatalf("essay grading response omitted saved text: %s", r.body)
	}
	grade := func(a string) string { return "/grading/attempts/" + a + "/questions/" + f.Essay }
	request(app, teacher, "PUT", grade(started.ID), `{"points_awarded":4,"finalized":true}`).want(t, 404)
	request(app, owner, "PUT", grade(started.ID), `{"points_awarded":3,"finalized":false}`).want(t, 200)
	if r := request(app, owner, "PUT", grade(started.ID), `{"points_awarded":4,"finalized":true}`).want(t, 200); !bytes.Contains(r.body, []byte(`"score":6`)) {
		t.Fatalf("unexpected final essay grading response: %s", r.body)
	}
	request(app, owner, "PUT", grade(late.ID), `{"points_awarded":0,"finalized":true}`).want(t, 200)
	request(app, owner, "POST", publish, "").want(t, 200)
	request(app, s1, "GET", "/results/"+started.ID, "").want(t, 200)
	request(app, s2, "GET", "/results/"+started.ID, "").want(t, 404)
	request(app, owner, "PUT", grade(started.ID), `{"points_awarded":4,"finalized":false}`).want(t, 200)
	request(app, s1, "GET", "/results/"+started.ID, "").want(t, 404)
	request(app, owner, "POST", exam+"/archive", "").want(t, 409)
	request(app, owner, "PUT", grade(started.ID), `{"points_awarded":4,"finalized":true}`).want(t, 200)
	request(app, owner, "POST", publish, "").want(t, 200)
	request(app, teacher, "POST", exam+"/archive", "").want(t, 404)
	request(app, owner, "POST", exam+"/archive", "").want(t, 200)
	request(app, owner, "POST", exam+"/archive", "").want(t, 200)
	request(app, owner, "PUT", grade(started.ID), `{"points_awarded":1,"finalized":true}`).want(t, 409)
	request(app, s1, "GET", "/results/"+started.ID, "").want(t, 200)
	request(app, s1, "GET", "/student/results", "").want(t, 200)
	request(app, owner, "GET", "/results/exams/"+f.ID, "").want(t, 200)
	reset := "/users/" + f.Students[1] + "/password"
	const replacement = `{"password":"New-synthetic-pass-16!"}`
	request(app, teacher, "POST", reset, replacement).want(t, 403)
	request(app, admin, "POST", reset, replacement).want(t, 204)
	request(replica, s2, "GET", "/auth/me", "").want(t, 401)
	request(app, testSession{}, "POST", "/auth/login", fmt.Sprintf(`{"username":%q,"password":%q}`, testfixture.StudentUsername(2), testfixture.Password)).want(t, 401)
	request(app, testSession{}, "POST", "/auth/login", fmt.Sprintf(`{"username":%q,"password":"New-synthetic-pass-16!"}`, testfixture.StudentUsername(2))).want(t, 200)
	request(app, admin, "DELETE", "/users/"+strings.ToUpper(f.Admin), "").want(t, 400)
	request(app, admin, "DELETE", "/users/"+f.Students[1], "").want(t, 204)
	request(replica, s2, "GET", "/auth/me", "").want(t, 401)
	request(app, s1, "POST", "/auth/logout", "").want(t, 200)
	request(replica, s1, "GET", "/auth/me", "").want(t, 401)
	t.Run("CSV imports", func(t *testing.T) {
		students := "/users/import.csv"
		const header = "username,full_name,email,password\n"
		const valid = header + "csv-student,CSV Student,csv@example.test,Synthetic-test-pass-42!\n"
		request(app, teacher, "POST", students, valid).want(t, 403)
		invalid := request(app, admin, "POST", students, valid+"CSV-STUDENT,Duplicate,,Synthetic-test-pass-42!\n").want(t, 422)
		if !bytes.Contains(invalid.body, []byte(`"line":3`)) || bytes.Contains(invalid.body, []byte(testfixture.Password)) {
			t.Fatalf("invalid diagnostics: %s", invalid.body)
		}
		request(app, admin, "POST", students+"?dry_run=true", valid).want(t, 200)
		request(app, admin, "POST", students, valid).want(t, 201)
		request(app, admin, "POST", students, valid).want(t, 422)
		login(t, app, "csv-student")
		var bank string
		if err := pool.QueryRow(ctx, `SELECT bank_id::text FROM questions WHERE id=$1::uuid`, f.MCQ).Scan(&bank); err != nil {
			t.Fatal(err)
		}
		qpath := "/question-banks/" + bank + "/questions/import.csv"
		const questionHeader = "question_type,prompt,difficulty,points,option_a,option_b,option_c,option_d,correct_option\n"
		const questions = questionHeader + "single_choice,CSV choice,easy,2,Yes,No,,,A\nessay,CSV essay,medium,4,,,,,\n"
		request(app, teacher, "POST", qpath, questions).want(t, 404)
		request(app, owner, "POST", qpath, questions+"essay,Malformed,easy,NaN,,,,,\n").want(t, 422)
		request(app, owner, "POST", qpath+"?dry_run=true", questions).want(t, 200)
		request(app, owner, "POST", qpath, questions).want(t, 201)
		request(app, owner, "POST", qpath, questions).want(t, 422)
		var audits int
		if err := pool.QueryRow(ctx, `SELECT count(*)::int FROM audit_logs WHERE action IN ('user.imported','question.imported')`).Scan(&audits); err != nil || audits != 3 {
			t.Fatalf("unexpected import audit count %d: %v", audits, err)
		}
	})
	for i := 0; i < 9; i++ {
		router, name := app, "fixture-unknown"
		if i%2 == 1 {
			router, name = replica, "FIXTURE-UNKNOWN"
		}
		r := request(router, testSession{}, "POST", "/auth/login", fmt.Sprintf(`{"username":%q,"password":"wrong"}`, name))
		if i < 8 {
			r.want(t, 401)
		} else {
			r.want(t, 429)
		}
	}
}
