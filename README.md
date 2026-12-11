# CBT Platform

Computer Based Test platform for Indonesian schools. The repository is organized as a Go REST API, Next.js web application, PostgreSQL migrations, and operational documentation.

## Local development

1. Copy `.env.example` to `.env`, add the Aiven `DATABASE_URL` (with `sslmode=require`), and set unique `SESSION_SECRET` and `CRON_SECRET` values.
2. Start the API and web containers with `docker compose up --build` (requires Docker Compose). Compose does not start a PostgreSQL container; it connects to the external database in `DATABASE_URL`.
3. The API health endpoint is `http://localhost:8080/healthz`; readiness is `http://localhost:8080/readyz`.
4. The web app is at `http://localhost:3000`.
5. Create the first administrator once with `docker compose exec -e BOOTSTRAP_USERNAME=admin -e BOOTSTRAP_PASSWORD=<12+-character-secret> api /bootstrap-admin` (optionally set `BOOTSTRAP_EMAIL`). It refuses to run after any user exists; choose a unique password.

The API applies Goose migrations during local Compose startup. For Vercel, run `go run ./cmd/migrate` once against the intended Aiven environment before routing traffic; the serverless function does not run DDL during requests. Never use the example secrets in production.

## Vercel deployment

See [docs/deployment-vercel.md](docs/deployment-vercel.md). Deploy `apps/api` and `apps/web` as separate Vercel projects. Store the Aiven connection URI and all secrets in Vercel's encrypted environment variables, not in source control. The API is implemented as a Go Function and uses Vercel Cron for scheduled attempt expiration and exam lifecycle transitions.

## Current scope

See [docs/progress.md](docs/progress.md) for implemented phases, known limitations, and next steps. This is an active implementation, not a production-certified system.
