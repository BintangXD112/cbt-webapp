# API

Base path: `/api/v1`. JSON responses use `application/json`; errors should use `{ "error": { "code": "...", "message": "..." } }`. All authenticated routes require server-side role checks; cookie-authenticated mutations additionally require CSRF validation. Health checks are `/healthz` and `/readyz`.

Implemented authentication routes:

- `POST /auth/login` accepts `{ "username": "...", "password": "..." }`, sets an HttpOnly session cookie, and returns the user and CSRF token.
- `GET /auth/me` returns the current user and a CSRF token for refreshing a browser session.
- `POST /auth/logout` requires `X-CSRF-Token`, revokes the server session, and expires cookies.

Implemented administration routes (role protected): `GET/POST /users`, `GET/PATCH/DELETE /users/{id}`, `GET/POST /classes`, `PATCH/DELETE /classes/{id}`, `POST /classes/{id}/students`, `DELETE /classes/{id}/students/{studentID}`, and `GET/POST /subjects`, `PATCH/DELETE /subjects/{id}`. User deactivation revokes sessions. Administrators can use `POST /users/{id}/password` to reset another account and revoke its sessions. Managing other administrator accounts requires a super admin.

Question bank routes support role-protected `GET/POST /question-banks`, `GET/PATCH/DELETE /question-banks/{id}`, question listing/creation under `/question-banks/{id}/questions`, and `GET/PUT/DELETE /questions/{id}`. Teachers can access only their owned banks; admins can access all banks. Question bodies/options are JSON objects, and correct-choice metadata is available only to authorized staff endpoints.

Examination staff endpoints provide `GET/POST /exams`, `GET/PATCH /exams/{id}`, `POST /exams/{id}/assignments`, and publish, unpublish, cancel and archive actions. Archiving preserves grades and result visibility and closes grading edits. Exam input accepts `subject_id`, `title`, ISO-8601 `starts_at`/`ends_at`, `duration_minutes`, `max_attempts`, `randomize_questions`, `randomize_options`, `result_visibility` (`hidden`, `after_publish`, or `immediate`), optional monitoring flags, and question IDs. Assignments accept `student_ids` and/or `class_ids`.

The student endpoints provide `GET /student/exams`, `POST /exams/{id}/attempts`, `GET /attempts/{id}`, versioned answer saves (`PUT /attempts/{id}/answers/{questionID}`, with `{ "answer": { ... }, "version": n }`), review flags, activity events, and idempotent submission. Start and answer deadlines are checked against PostgreSQL time; objective scoring occurs inside the submission transaction. The submit response includes the score only for exams configured for immediate visibility. The server returns only the student's persisted question and option order and does not include correct answer metadata.

Essay grading endpoints are `GET /grading/pending`, `GET /grading/attempts/{id}`, and `PUT /grading/attempts/{id}/questions/{questionID}` with `{ "points_awarded": n, "feedback": "...", "finalized": true }`. Grade revisions are retained. Result endpoints are `GET /student/results`, `GET /results/{id}`, `GET /results/exams/{id}`, `POST /exams/{id}/results/publish`, and admin CSV export `GET /results/exams/{id}/export.csv`. Result publishing requires an ended exam and completed essay grading.

Monitoring endpoints are `GET /monitoring/exams`, `GET /monitoring/exams/{id}`, and `GET /monitoring/exams/{id}/activity`; teachers can inspect only their own exams, while admins and supervisors can inspect all. Super-admin settings are `GET /settings`, `PATCH /settings/school`, and `PATCH /settings/monitoring`. Application monitoring defaults are copied into new exam configuration; browser events are evidence for review, not proof of misconduct.

The CSV endpoints support dry-run validation and atomic writes. See [CSV imports](csv-import.md) for roles, templates, limits and error handling.

`/api/v1/health` reports API process status. See the [OpenAPI specification](openapi.yaml) for the route inventory and request schemas.
