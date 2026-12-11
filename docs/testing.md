# Verification and load testing

Use Go 1.27.5 or newer, Node.js and a disposable PostgreSQL database. Set `CBT_TEST_DATABASE_URL` to opt into database-backed tests. The role needs permission to create a schema and apply the migrations. Tests migrate and populate a distinct schema with synthetic data, then drop it on exit.

## PostgreSQL

From `apps/api` run `go test ./...` for the Go suite. To repeat only the real PostgreSQL workflow:

```sh
CBT_TEST_DATABASE_URL='postgres://cbt_test@127.0.0.1:5432/cbt_test?sslmode=disable' \
  go test -count=1 -v -run '^TestPostgresExamWorkflow$' ./internal/platform/httpserver
```

Two API routers share a PostgreSQL pool. The workflow covers concurrent starts, persisted question/option order, authoritative deadlines across a real lock wait, stale and concurrent autosaves, resume, concurrent submission, objective grading, essay draft/final/revision, result publication and archival, RBAC, IDOR, session revocation and CSV imports.

## Playwright

From the repository root:

```sh
npm ci --prefix apps/web
npm ci --prefix tests/e2e
npm run install:chromium --prefix tests/e2e -- --only-shell
CBT_TEST_DATABASE_URL='postgres://cbt_test@127.0.0.1:5432/cbt_test?sslmode=disable' \
  npm test --prefix tests/e2e
```

The suite starts a fixture API on loopback port 18080 and Next.js on loopback port 13000. Chromium exercises student login, answer saving, review, resume, submission and the owning teacher's essay grade through real browser pages and API acknowledgements. An absolute `PLAYWRIGHT_BROWSERS_PATH` can keep browser artifacts under the checkout. Use the same value for install and tests. On Windows, forcibly stopping the fixture may leave its disposable schema behind.

## Load test

Set `CBT_TEST_DATABASE_URL` to the disposable database. From `apps/api`:

```sh
CBT_LOAD_STUDENTS=300 go test -count=1 -v -run '^TestPostgresExamLoad$' ./internal/platform/httpserver
```

On PowerShell, assign environment variables before invoking the command, e.g. `$env:CBT_LOAD_STUDENTS = '300'`. The test uses loopback HTTP, a cookie jar and TCP connection per simulated browser, and one Go API process. It ramps login and session checks across 18 seconds, then releases all authenticated students to start a 30-question randomized exam. Students retrieve the attempt, autosave eight answers at 350–999 ms intervals, and submit. The report includes per-operation nearest-rank p50, p95 and p99, errors, elapsed time, runtime environment and database connection limits. A partial scenario fails the test.

`CBT_LOAD_POOL` defaults to 40 and accepts 2–50. Set it to 5 to approximate one Vercel instance's application pool. `CBT_LOAD_LOGIN_RAMP` defaults to `18s` and accepts `0s`–`45s`. This benchmark excludes internet latency, Vercel scaling and cold starts, Aiven network constraints, media, and browser frontend load.

## Measurements

On 11 December 2026, both runs completed 300 student workflows and 3,900 HTTP operations with zero errors. The generator, Go 1.27.5 Windows/amd64 API and PostgreSQL 17.12 ran on the same host with eight logical CPUs and `max_connections=100`. Elapsed scenario time was 26.901 seconds with a 40-connection application pool and 26.079 seconds with a five-connection pool.

| Operation | Samples per run | Pool 40 p50 / p95 / p99 (ms) | Pool 5 p50 / p95 / p99 (ms) |
| --- | ---: | ---: | ---: |
| Login | 300 | 63.667 / 100.720 / 111.659 | 72.536 / 133.793 / 225.572 |
| Session | 300 | 0 / 4.006 / 8.529 | 0.998 / 5.104 / 10.043 |
| Start | 300 | 1375.218 / 1732.514 / 1874.611 | 458.294 / 846.539 / 877.015 |
| Retrieve | 300 | 547.519 / 1290.628 / 1491.730 | 641.829 / 905.704 / 936.545 |
| Autosave | 2,400 | 2.729 / 4.048 / 6.210 | 2.746 / 3.673 / 5.359 |
| Submit | 300 | 6.091 / 9.008 / 15.435 | 6.082 / 9.536 / 19.153 |

Two development runs using a shared HTTP transport generated a TCP connection burst at exam start. Windows refused connections, yielding 93/2,970 errors (3.13%) and 54/3,365 errors (1.60%). The final runner maintains an independent connection for each authenticated client during the login ramp. The passing runs apply to this scenario and local environment. Production capacity and an unramped connection burst remain unverified.
