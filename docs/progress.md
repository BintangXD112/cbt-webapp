# Implementation progress

## Plan

1. Foundation: monorepo, Go/Next.js services, PostgreSQL migrations, Compose, and architecture/API/database docs.
2. Authentication and administration: secure sessions, RBAC, user/class/subject operations.
3. Question banks and exam scheduling, assignment, publication, and lifecycle.
4. Server-authoritative attempts, autosave/resume, deadline expiration, monitoring, grading, and results.
5. Staff/student workflows, integration coverage, performance verification, and deployment review.

## Checklist

- [x] Go API with Chi, pgx pool, Goose migrations, slog, health/readiness, bounded HTTP timeouts, and graceful shutdown
- [x] Next.js App Router with strict TypeScript, responsive styles, and Indonesian interface
- [x] Docker Compose, environment template, bootstrap-admin executable, and setup instructions
- [x] Aiven external database configuration and separate Vercel Go Function deployment adapter/Cron route
- [x] Normalized schema, constraints, indexes, seeded roles/settings, and six migrations
- [x] Argon2id passwords, opaque server sessions, HttpOnly cookies, CSRF checks, revocation, throttling, and audit records
- [x] Server enforced user, class, subject, question bank, question, exam, assignment, and exam lifecycle APIs
- [x] Atomic exam start, persisted random ordering, authoritative deadlines, version ordered autosaves, resume, review markers, event logging, and idempotent objective grading/submission
- [x] Background expiration and scheduled exam lifecycle processing
- [x] Essay grading revisions, result publication, student results, CSV export, and supervisor monitoring APIs
- [x] Student exam list/interface, autosave feedback, activity hooks, staff user/class/subject/question/exam management, essay grading, monitoring, settings, student results, and staff result publication/export pages
- [x] Go unit tests and web production build/typecheck
- [ ] Full edit/delete coverage on every management page; student/question CSV imports; secure object storage/media upload
- [ ] Database integration tests, E2E flows, and repeatable load test
- [ ] Security review, production deployment validation, and concurrency measurements

## Current status

The repository contains a functional student attempt flow and working staff screens for creating users/classes/subjects, question banks/questions, scheduled exams, assignments, monitoring, essay grading, settings, student results, and staff result publication/export. It is not production ready and does not yet satisfy all requested deliverables. Several staff screens cover create/list workflows rather than full edit/delete workflows; student CSV import, question CSV import, and media upload are not implemented. There are no real PostgreSQL integration/E2E/load tests, and no concurrency benchmark has been run. Bootstrap credentials must be created by an operator and the sample environment secrets must be replaced. Vercel configuration is prepared but has not been deployed. A direct Aiven connection attempt from this restricted workspace failed because outbound TCP access is denied, so the database has not been inspected and migrations have not been applied.

Process-local login throttling is suitable only for a single API process; horizontally scaled deployments need a shared limiter. The browser activity hooks record limited visibility/fullscreen/clipboard events and cannot guarantee cheating prevention. Docker is unavailable in this workspace, so containers and Compose startup have not been checked. No connected PostgreSQL instance has been used to apply migrations or execute integration flows. The Next.js build succeeds under a temporary drive alias because the workspace path includes `!` and Next build tooling has trouble resolving that path directly.

## Verification

- `go test ./...` in `apps/api`: passed (unit tests only; no DB-backed suite).
- `npm run typecheck` in `apps/web`: passed.
- `npm run build` in `apps/web`: passed with Next.js 16.5.1 using drive alias `R:`.
- `npm audit --omit=dev`: could not reach npm's advisory endpoint during the latest check; a prior run passed with zero production dependency advisories.
- Docker Compose and Aiven migration execution: not run from this workspace.
- 300-user concurrency target: not measured.

## Exact next steps

1. Complete edit/delete controls on management pages and decide whether to implement CSV user/question import.
2. Expand OpenAPI to enumerate remaining route variants and request schemas.
3. Add PostgreSQL integration tests for transactions, attempt races, answer ordering, deadlines, and result publication, plus Playwright flows and load script.
4. Run the migration stack and end-to-end workflows against PostgreSQL and Compose in an environment with Docker/database access.
5. Perform security review and a measured load test before deployment claims.
