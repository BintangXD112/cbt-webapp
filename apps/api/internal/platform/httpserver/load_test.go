package httpserver_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"cbt-platform/apps/api/internal/config"
	"cbt-platform/apps/api/internal/platform/httpserver"
	"cbt-platform/apps/api/internal/testfixture"
)

type loadMetric struct {
	stage   string
	elapsed time.Duration
	err     error
}

func TestPostgresExamLoad(t *testing.T) {
	value := os.Getenv("CBT_LOAD_STUDENTS")
	if value == "" {
		t.Skip("set CBT_LOAD_STUDENTS to enable the synthetic load scenario")
	}
	students, err := strconv.Atoi(value)
	if err != nil || students < 1 || students > 300 {
		t.Fatal("CBT_LOAD_STUDENTS must be between 1 and 300")
	}
	dsn := os.Getenv("CBT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("CBT_TEST_DATABASE_URL is required for load testing")
	}
	poolSize := 40
	if value := os.Getenv("CBT_LOAD_POOL"); value != "" {
		poolSize, err = strconv.Atoi(value)
		if err != nil || poolSize < 2 || poolSize > 50 {
			t.Fatal("CBT_LOAD_POOL must be between 2 and 50")
		}
	}
	ramp := 18 * time.Second
	if value := os.Getenv("CBT_LOAD_LOGIN_RAMP"); value != "" {
		ramp, err = time.ParseDuration(value)
		if err != nil || ramp < 0 || ramp > 45*time.Second {
			t.Fatal("CBT_LOAD_LOGIN_RAMP must be between 0 and 45s")
		}
	}
	ctx := t.Context()
	pool, cleanup, err := testfixture.Open(ctx, dsn, int32(poolSize))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	f, err := testfixture.Seed(ctx, pool, students)
	if err != nil {
		t.Fatal(err)
	}
	if err = testfixture.AddLoadQuestions(ctx, pool, f); err != nil {
		t.Fatal(err)
	}
	var postgres, maxConnections string
	if err = pool.QueryRow(ctx, `SELECT current_setting('server_version'),current_setting('max_connections')`).Scan(&postgres, &maxConnections); err != nil {
		t.Fatal(err)
	}

	app := httpserver.New(pool, config.Config{WebOrigin: browserOrigin, SessionTTL: time.Hour}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	server := httptest.NewServer(app)
	defer server.Close()
	metrics := make(chan loadMetric, students*13)
	startSignal := make(chan struct{})
	var logins, workflows sync.WaitGroup
	logins.Add(students)
	workflows.Add(students)
	begin := time.Now()
	for i := 1; i <= students; i++ {
		go func(i int) {
			defer workflows.Done()
			time.Sleep(time.Duration(i-1) * ramp / time.Duration(students))
			jar, _ := cookiejar.New(nil)
			// Retain one connection per simulated browser during the login ramp.
			transport := http.DefaultTransport.(*http.Transport).Clone()
			transport.MaxConnsPerHost = 1
			defer transport.CloseIdleConnections()
			client := &http.Client{Jar: jar, Transport: transport, Timeout: 30 * time.Second}
			csrf := ""
			call := func(stage, method, path string, in, out any, want int) bool {
				at := time.Now()
				err := loadRequest(client, server.URL+"/api/v1"+path, csrf, method, in, out, want)
				metrics <- loadMetric{stage, time.Since(at), err}
				return err == nil
			}
			var session struct {
				CSRF string `json:"csrf_token"`
			}
			ok := call("login", "POST", "/auth/login", map[string]string{"username": testfixture.StudentUsername(i), "password": testfixture.Password}, &session, 200)
			csrf = session.CSRF
			if ok {
				ok = call("session", "GET", "/auth/me", nil, nil, 200)
			}
			logins.Done()
			if !ok {
				return
			}
			<-startSignal
			var started struct{ ID string }
			if !call("start", "POST", "/exams/"+f.ID+"/attempts", nil, &started, 201) {
				return
			}
			path := "/attempts/" + started.ID
			var restored struct {
				Questions []struct {
					ID      string
					Type    string `json:"question_type"`
					Options []struct{ ID string }
				}
			}
			if !call("retrieve", "GET", path, nil, &restored, 200) {
				return
			}
			if len(restored.Questions) != 30 {
				metrics <- loadMetric{stage: "payload", err: fmt.Errorf("expected 30 questions, got %d", len(restored.Questions))}
				return
			}
			for n := 0; n < 8; n++ {
				q := restored.Questions[(i+n)%len(restored.Questions)]
				answer := map[string]string{"text": "Synthetic essay answer"}
				if q.Type == "single_choice" {
					answer = map[string]string{"option_id": q.Options[(i+n)%len(q.Options)].ID}
				}
				time.Sleep(time.Duration(350+(i*71+n*37)%650) * time.Millisecond)
				if !call("autosave", "PUT", path+"/answers/"+q.ID, map[string]any{"answer": answer, "version": 1}, nil, 200) {
					return
				}
			}
			call("submit", "POST", path+"/submit", nil, nil, 200)
		}(i)
	}
	logins.Wait()
	close(startSignal)
	workflows.Wait()
	close(metrics)
	reportLoad(t, metrics, students, time.Since(begin), ramp, postgres, maxConnections, poolSize)
}

func loadRequest(client *http.Client, url, csrf, method string, in, out any, want int) error {
	var body []byte
	if in != nil {
		var err error
		body, err = json.Marshal(in)
		if err != nil {
			return err
		}
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != want {
		detail, _ := io.ReadAll(io.LimitReader(response.Body, 512))
		return fmt.Errorf("HTTP %d, expected %d: %s", response.StatusCode, want, detail)
	}
	if out == nil {
		_, err = io.Copy(io.Discard, response.Body)
		return err
	}
	return json.NewDecoder(response.Body).Decode(&struct {
		Data any `json:"data"`
	}{Data: out})
}

func reportLoad(t *testing.T, samples <-chan loadMetric, students int, elapsed, ramp time.Duration, postgres, maxConnections string, poolSize int) {
	type stageResult struct {
		timings []time.Duration
		errors  int
	}
	stages := map[string]*stageResult{}
	total, failures := 0, 0
	for sample := range samples {
		if stages[sample.stage] == nil {
			stages[sample.stage] = &stageResult{}
		}
		stage := stages[sample.stage]
		stage.timings = append(stage.timings, sample.elapsed)
		total++
		if sample.err != nil {
			failures++
			stage.errors++
			if stage.errors <= 2 {
				t.Logf("%s error: %v", sample.stage, sample.err)
			}
		}
	}
	t.Logf("%d students, 30 questions, 8 paced autosaves, login ramp %s, total %s, Go %s/%s %s, %d logical CPUs, PostgreSQL %s, max_connections=%s, pool=%d", students, ramp, elapsed.Round(time.Millisecond), runtime.GOOS, runtime.GOARCH, runtime.Version(), runtime.NumCPU(), postgres, maxConnections, poolSize)
	for _, name := range []string{"login", "session", "start", "retrieve", "autosave", "submit"} {
		stage := stages[name]
		if stage == nil {
			continue
		}
		slices.Sort(stage.timings)
		percentile := func(p float64) time.Duration {
			return stage.timings[int(math.Ceil(p*float64(len(stage.timings))))-1].Round(time.Microsecond)
		}
		t.Logf("%-8s n=%d errors=%d p50=%s p95=%s p99=%s", name, len(stage.timings), stage.errors, percentile(.50), percentile(.95), percentile(.99))
	}
	t.Logf("request error rate %d/%d (%.2f%%)", failures, total, 100*float64(failures)/float64(total))
	if failures != 0 || total != students*13 {
		t.Fatal("load scenario did not complete successfully for every student")
	}
}
