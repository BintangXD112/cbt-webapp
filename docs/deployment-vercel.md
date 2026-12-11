# Deploying to Vercel with Aiven PostgreSQL

This repository uses two Vercel projects from the same repository: the Go API and the Next.js web app. The API uses Vercel's Go Function runtime, which Vercel currently documents as Beta. The project intentionally does not use a Docker PostgreSQL container; local Compose services connect to the configured external `DATABASE_URL`.

## 1. Configure the Aiven database

Use the Aiven URI provided for database `cbt_exam`, retaining `sslmode=require`. Do not commit credentials or paste the password into source files. Restrict Aiven's allowed inbound network sources to the egress addresses available for the chosen Vercel plan/region; do not open PostgreSQL to the whole internet. If Vercel cannot provide stable egress for the deployment, use an Aiven-compatible private networking/fixed-egress option before production. In the Vercel **API project** settings, add:

| Variable | Value |
| --- | --- |
| `DATABASE_URL` | Full Aiven PostgreSQL URI, including password and `sslmode=require` |
| `APP_ENV` | `production` |
| `WEB_ORIGIN` | Exact HTTPS origin of the deployed frontend (no trailing slash) |
| `SESSION_SECRET` | At least 32 cryptographically random characters |
| `SESSION_TTL` | `12h` or the school's chosen session lifetime |
| `CRON_SECRET` | Independent long random value used by Vercel Cron |

Set `DATABASE_URL`, `SESSION_SECRET`, and `CRON_SECRET` as encrypted Vercel environment variables for Production, Preview, and Development only where each environment uses its intended database/secrets. Never use the production Aiven password in Preview deployments.

Before applying migrations, make a provider-side backup or snapshot and confirm that this Aiven database is dedicated to the CBT app. The migration command applies all pending schema changes and is intentionally run outside request handling:

```powershell
$env:DATABASE_URL = "<Aiven URI from the Vercel project environment>"
Set-Location apps/api
go run ./cmd/migrate
```

For local Compose, copy `.env.example` to `.env`, enter the Aiven URI and local-only secrets, then run `docker compose up --build`. The Compose API still runs the server entrypoint, which applies Goose migrations at startup. Do not expose local Compose ports in production.

## 2. Deploy the API project

Create a Vercel project connected to this repository with **Root Directory** set to `apps/api`. Vercel discovers `go.mod` and the Go function at `api/index.go`; `vercel.json` forwards `/api/v1/*` to the Chi router and registers a one-minute maintenance Cron. The function keeps a small `pgxpool` for warm invocations. Its instance pool limit is five connections; account for Vercel instance scaling when sizing Aiven connections and use Aiven's pooler if the service offers one.

The Cron endpoint is `/api/v1/internal/cron` and fails closed unless the request contains the configured `Authorization: Bearer …` value. Vercel Cron runs on Production deployments. This job runs once per minute, which requires Vercel Pro or Enterprise; Vercel Hobby only supports daily schedules and will reject this configuration. It expires disconnected attempts and advances scheduled exam lifecycle states. The student API still enforces deadlines on every answer and submission independently of Cron.

The Go runtime is Beta and function duration/memory/region are configured in `apps/api/vercel.json`. Verify the selected Vercel plan, Go runtime availability, function region and limits before a school deployment. The configured region is Singapore (`sin1`), which should be reviewed against the exact Aiven service region and latency.

## 3. Deploy the web project

Create a second Vercel project from the same repository with **Root Directory** `apps/web` and Next.js framework detection enabled. Set this build-time variable:

```text
NEXT_PUBLIC_API_URL=https://<API-project-domain>/api/v1
```

The API project must set `WEB_ORIGIN` to the deployed frontend origin. Because `NEXT_PUBLIC_API_URL` is embedded into the client bundle, redeploy the web project after changing it.

## 4. Post-deploy checks

1. Run migrations against the intended Aiven environment before routing traffic to the deployment.
2. Check `https://<API-project-domain>/healthz` and `/readyz`.
3. Verify browser login/logout and CSRF-protected mutations from the configured frontend origin.
4. Confirm Vercel Cron invocation succeeds and scheduled exams expire/transition.
5. Confirm database connections return to idle and Aiven does not approach its connection limit during representative load.

The current project has not been deployed to Vercel or connected to Aiven from this workspace. Validate migrations, CORS/cookie behavior, Cron, and concurrent attempts in a non-production environment before scheduled exams.

## References

- [Vercel Go Functions runtime](https://vercel.com/docs/functions/runtimes/go)
- [Vercel Functions configuration](https://vercel.com/docs/functions/configuring-functions)
- [Vercel Cron authentication](https://vercel.com/kb/guide/ship-an-express-app-on-vercel)
- [Vercel database connection pooling guidance](https://vercel.com/kb/guide/connection-pooling-with-functions)
