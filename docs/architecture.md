# Architecture

The system uses a modular monolith: Next.js App Router communicates with a versioned Go REST API; PostgreSQL is the durable source of truth. Go modules are organized by domain and keep transport, service, and persistence responsibilities separate. The initial API foundation provides bounded HTTP timeouts, request IDs, readiness checks, structured JSON logs, a pgx pool, and startup Goose migrations.

Sessions are intended to be opaque random bearer values stored only as hashes in PostgreSQL and delivered with HttpOnly, Secure-in-production, SameSite cookies. Cookie-authenticated mutations require CSRF validation. Browser state is never authoritative for the timer, grades, or saved answers.

```mermaid
flowchart LR
  Browser[Next.js Web] -->|HTTPS JSON /api/v1| API[Go + Chi]
  API -->|pgx pool / transactions| DB[(PostgreSQL)]
  API --> Auth[Session + RBAC]
  API --> Domains[Domain modules]
  Domains --> DB
```

The attempt design persists the randomized question and option ordering, enforces one in-progress attempt per student and exam with a partial unique index, and associates every answer with the attempt question. Critical start/save/submit/grading transitions must use transactions and lock the attempt row. Expiration is derived from the earlier of start plus duration and exam end time.
