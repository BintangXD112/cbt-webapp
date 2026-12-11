# Deploying to Vercel with Aiven PostgreSQL

The repository root `vercel.json` defines a Vercel Services deployment with two services: a Go API rooted at `apps/api` and a Next.js web app rooted at `apps/web`. Both services deploy together on the same domain. Vercel Services is currently a beta feature; enable/select the Services framework for the Vercel project if the dashboard requests it.

## Service routes

- `/api/v1/*`, `/healthz`, and `/readyz` are routed publicly to `api`.
- All other paths are routed publicly to `web`.
- The API service internally rewrites API and health paths to the Go function in `apps/api/api/index.go`, preserving the original path for Chi.
- The frontend calls the same-origin `/api/v1` path. There are no service bindings: requests originate in the student's/admin's browser and go through the public same-origin route table, and the API does not call the web service.
- The one-minute Vercel Cron invokes `/api/v1/internal/cron`; the API requires `Authorization: Bearer <CRON_SECRET>`.
- The one-minute schedule requires Vercel Pro or Enterprise and will fail deployment validation on Hobby.

## Configure Aiven and Vercel environment variables

Use the Aiven URI for database `cbt_exam` and keep `sslmode=require`. In Vercel project settings, add these encrypted variables for the environments that need them:

| Variable | Value |
| --- | --- |
| `DATABASE_URL` | Full Aiven PostgreSQL URI including password and `sslmode=require` |
| `APP_ENV` | `production` |
| `WEB_ORIGIN` | Exact HTTPS origin of the deployed application, without a trailing slash |
| `SESSION_SECRET` | At least 32 cryptographically random characters |
| `SESSION_TTL` | `12h` or the school's selected session lifetime |
| `CRON_SECRET` | Independent long random value for Cron authentication |
| `NEXT_PUBLIC_API_URL` | `/api/v1` (set as a web build environment variable) |

Do not put production Aiven credentials in Preview deployments. Restrict Aiven inbound network sources to the egress addresses available for the chosen Vercel plan/region. If stable egress is unavailable, configure a provider-supported private networking or fixed-egress option before production; do not expose PostgreSQL to the whole internet.

Before applying migrations, take a provider-side backup and confirm the Aiven database is dedicated to CBT. Run migrations once against the intended database, outside request handling:

```powershell
$env:DATABASE_URL = "<Aiven URI from the Vercel project environment>"
Set-Location apps/api
go run ./cmd/migrate
```

## Local development

Copy `.env.example` to `.env` and set local-only secrets. `docker compose up --build` runs the web and API containers and connects them to the external database in `DATABASE_URL`; it does not start a PostgreSQL container. Compose sets the browser API URL to `http://localhost:8080/api/v1` while the Vercel deployment uses same-origin `/api/v1`.

## Post-deployment checks

1. Run migrations against the intended Aiven database before routing traffic.
2. Check `/healthz` and `/readyz` on the deployment domain.
3. Verify login, logout, and CSRF-protected mutations through the same-origin API path.
4. Confirm the Cron invocation succeeds and scheduled exams expire/transition.
5. Confirm Aiven connections return to idle and stay below the connection limit under representative load.

Validate migrations, session cookies, Cron, and concurrent attempts in a non-production environment before scheduled exams. Choose a function region near Aiven in the project settings. The API function pool is limited to five connections per warm instance, so account for Vercel scaling and use Aiven's pooler if available.
