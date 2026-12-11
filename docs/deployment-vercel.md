# Deploying to Vercel with Aiven PostgreSQL

The repository root `vercel.json` defines a Vercel Services deployment with two services: a Go API rooted at `apps/api` and a Next.js web app rooted at `apps/web`. Both services deploy together on the same domain. Vercel Services is currently a beta feature; enable/select the Services framework for the Vercel project if the dashboard requests it.

## Service routes

- `/api/v1/*`, `/healthz`, and `/readyz` are routed publicly to `api`.
- All other paths are routed publicly to `web`.
- The API service starts the Go HTTP server from `apps/api/cmd/vercel/main.go` on the Vercel-provided `PORT`. Chi receives the original request paths from the service rewrites.
- The frontend calls `/api/v1` on the browser's current origin. Vercel mode accepts HTTPS mutations from the matching request host and honors the configured `WEB_ORIGIN`. There are no service bindings: requests originate in the student's/admin's browser and go through the public same-origin route table, and the API does not call the web service.
- The maintenance endpoint `/api/v1/internal/cron` requires `Authorization: Bearer <CRON_SECRET>`.
- The integration branch omits a Vercel Cron schedule so Preview validates on Hobby. Deployments that need background maintenance every minute require Pro or Enterprise and an explicit schedule. The standalone API continues to run its scheduler.

## Configure Aiven and Vercel environment variables

Use the Aiven URI for database `cbt_exam` and keep `sslmode=require`. In Vercel project settings, add these encrypted variables for the environments that need them:

| Variable | Value |
| --- | --- |
| `DATABASE_URL` | Full Aiven PostgreSQL URI including password and `sslmode=require` |
| `APP_ENV` | `production` |
| `WEB_ORIGIN` | Exact HTTPS origin of the deployed application, without a trailing slash |
| `SESSION_TTL` | `12h` or the school's selected session lifetime |
| `CRON_SECRET` | Independent long random value when invoking scheduled maintenance |
| `NEXT_PUBLIC_API_URL` | `/api/v1` (set as a web build environment variable) |

Do not put production Aiven credentials in Preview deployments. Restrict Aiven inbound network sources to the egress addresses available for the chosen Vercel plan/region. If stable egress is unavailable, configure a provider-supported private networking or fixed-egress option before production; do not expose PostgreSQL to the whole internet.

Use Go 1.27.5 or newer. Before applying migrations, take a provider-side backup and confirm the Aiven database is dedicated to CBT. The hardening release requires migration 007 for login and readiness. Run migrations once against the intended database, outside request handling:

```powershell
$env:DATABASE_URL = "<Aiven URI from the Vercel project environment>"
Set-Location apps/api
go run ./cmd/migrate
```

## Live audit on 11 December 2026

Vercel reported a READY production deployment in function region `iad1`. On the custom domain, `/healthz`, `/readyz` and `/api/v1/health` returned 200. Unauthenticated `/api/v1/auth/me` and `/api/v1/internal/cron` returned 401. The live API sent HSTS and used the Vercel alias as its configured allowed origin. These probes exercised the existing deployment. Staging deployment of this branch, successful authenticated cron executions, live browser login across aliases, DB failover recovery and cloud load remain unverified. [Services routing](https://vercel.com/kb/guide/vercel-services), [Vercel Go runtime](https://vercel.com/docs/functions/runtimes/go), [Cron authentication](https://vercel.com/docs/schedules/cron-jobs/manage-cron-jobs).

## Integration Preview

For an integration Preview, deploy the tested branch or upload a clean checkout with `vercel deploy --environment preview`. Use a dedicated database with synthetic data and a Preview-only `DATABASE_URL`. Apply migrations to that database before smoke testing. On Vercel, the API defaults to secure cookies and uses `VERCEL_URL` when `WEB_ORIGIN` is unset. Enable Vercel system environment variables if relying on these defaults.

`GET /healthz` checks function liveness. `GET /readyz` also requires a working database connection and the login-rate-limit migration. Verify both from the actual Preview URL before testing authentication and exam workflows.

## Local development

Copy `.env.example` to `.env` and set local-only secrets. `docker compose up --build` runs the web and API containers and connects them to the external database in `DATABASE_URL`; it does not start a PostgreSQL container. Compose sets the browser API URL to `http://localhost:8080/api/v1` while the Vercel deployment uses same-origin `/api/v1`.

## Post-deployment checks

1. Run migrations against the intended Aiven database before routing traffic.
2. Check `/healthz` for liveness and `/readyz` for connectivity and migration 007. In staging, verify readiness returns 503 during a database outage and recovers once PostgreSQL is reachable.
3. Verify login, logout, and CSRF-protected mutations through the same-origin API path.
4. On deployments with scheduled maintenance enabled, confirm Cron succeeds and scheduled exams expire/transition.
5. Confirm Aiven connections return to idle and stay below the connection limit under representative load.

Validate migrations, session cookies, Cron, and concurrent attempts in a non-production environment before scheduled exams. Choose a function region near Aiven in the project settings. The function reuses a lazy pool with up to five connections per warm instance, zero minimum idle connections and a three-second connection timeout. Size the database for aggregate function instances and reserve connections for migrations and operations. Validate prepared-statement behavior with the selected Aiven pooler mode.
