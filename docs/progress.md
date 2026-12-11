# CBT implementation progress

## Implemented

- Go API with Chi and pgx, Next.js frontend, PostgreSQL migrations and a same-origin Vercel Services configuration.
- School accounts, classes, enrollments and subjects, owned question banks, staff exam setup, versioned student autosave/resume, monitoring, essay grading and results.
- Production hardening adds shared PostgreSQL login throttling, post-lock deadline enforcement, a non-destructive archive workflow, administrator password reset with session revocation, transactional student/question CSV imports, migration-aware readiness, and recoverable cold-start connection failures.
- The scheduler now transitions overdue scheduled exams directly to ended. Essay grading handles initial finalization and ungraded detail reads. Student submit responses honor result visibility. The original PostgreSQL schema installs cleanly through migration 007.

## Tested

- Go regression and real PostgreSQL workflow suites passed on PostgreSQL 17.12.
- Playwright Chromium passed the student login/start/save/review/resume/submit workflow and the owning teacher's essay grading workflow.
- The OpenAPI 3.1 schema validates and matches all 66 registered method/path pairs, including the Vercel adapter's cron operations. Next.js typecheck and production build passed. Go was upgraded to 1.27.5, with patched pgx and x/text. Govulncheck found zero vulnerabilities reachable from the Go code. Its package and module inventory still included advisories outside the reported call paths. The production npm lockfile audit found zero advisories.
- Vercel production metadata reported READY. Read-only probes on the existing deployment confirmed HTTP 200 for public health/readiness and HTTP 401 for unauthenticated session and cron routes.

## Measured

See [the load runbook and measurements](testing.md) for the local 300-student scenario, latency percentiles, request error rate and database constraints.

## Unverified or pending

- Deployment of this revision, migration 007 on Aiven, authenticated scheduled cron behavior, post-outage recovery in Vercel, and production-scale Vercel/Aiven concurrency.
- Complete management UI coverage. The archive, password reset and CSV functions are exposed through the API. Secure media storage and uploads remain pending.
- Staff MFA and end-to-end auditing of older management writes. See [security review](security.md) and [Vercel deployment](deployment-vercel.md).

See [OpenAPI](openapi.yaml), [API overview](api.md), and [CSV templates](csv-import.md).
