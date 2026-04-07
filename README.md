# Swing Score API

Go HTTP API for the Swing Score competition app (Chi, GORM, PostgreSQL).

| | |
|--|--|
| **This repo** | [github.com/MehmetFiratKomurcu/swing-score-api](https://github.com/MehmetFiratKomurcu/swing-score-api) |
| **Frontend (Vite/React)** | [github.com/MehmetFiratKomurcu/swing-score-ui](https://github.com/MehmetFiratKomurcu/swing-score-ui) |

The UI is a separate repository; production builds set `VITE_API_URL` to this API’s HTTPS origin. Configure `CORS_ORIGINS` and `FRONTEND_URL` to match the deployed UI.

Schema is a single SQL migration (`migrations/000001_initial_schema.up.sql`; see `scripts/migrate-up.sh` when using the local Docker Postgres container).

## Local PostgreSQL

For development, Postgres is defined in `docker-compose.yml` in this directory (committed to the repo so it travels with the API). Production (e.g. Coolify) uses its own database service; this compose file is not required there.

```bash
docker compose up -d
```

Then run `./scripts/migrate-up.sh` or apply `migrations/000001_initial_schema.up.sql` with `psql`.

## Configuration

Copy `.env.example` to `.env` and set:

| Variable | Required | Description |
|----------|----------|-------------|
| `DATABASE_URL` | Yes | PostgreSQL connection string |
| `JWT_SECRET` | Yes | Secret for signing access tokens (use a long random string in production) |
| `JWT_EXPIRY` | No | Token lifetime (default `168h` = 7 days) |
| `FRONTEND_URL` | For password reset emails | Origin of the web app, no trailing slash (e.g. `http://localhost:5173`) |
| `RESEND_API_KEY` | For password reset emails | [Resend](https://resend.com) API key |
| `MAIL_FROM` | For password reset emails | Verified sender address in Resend |
| `PORT` | No | Listen port (default `8080`) |
| `CORS_ORIGINS` | No | Comma-separated allowed origins |

`ADMIN_TOKEN` is no longer used; clients authenticate with `Authorization: Bearer <jwt>` from `POST /api/auth/login`.

## First-time database setup

1. Apply schema: `psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f migrations/000001_initial_schema.up.sql`, or `./scripts/migrate-up.sh` when using the local Docker Postgres container.  
   **Empty database only** — if an older version of this project already applied the previous multi-step migrations, the end state matches; do not re-run `000001` on that database.

2. Create the first user (no public registration):

   ```bash
   export DATABASE_URL=postgres://...
   go run ./cmd/createuser -email you@example.com -password 'your-secure-password'
   ```

   The command prints the new user’s UUID.

3. **Assign existing events** (created before multi-tenant `user_id`) to that account:

   ```sql
   UPDATE events SET user_id = 'PASTE-USER-UUID-HERE' WHERE user_id IS NULL;
   ```

   New events created in the app automatically get `user_id` from the signed-in user.

4. Optionally enforce `NOT NULL` on `events.user_id` after every row has an owner:

   ```sql
   ALTER TABLE events ALTER COLUMN user_id SET NOT NULL;
   ```

## Auth endpoints (public)

- `POST /api/auth/login` — `{ "email", "password" }` → `{ "token", "user" }`
- `POST /api/auth/forgot-password` — `{ "email" }` → always `200` with a neutral message
- `POST /api/auth/reset-password` — `{ "token", "new_password" }` (min 8 characters)

All other `/api/*` routes require `Authorization: Bearer <token>`.

## Run the API locally

```bash
cp .env.example .env   # edit DATABASE_URL, JWT_SECRET, etc.
go run ./cmd/api
```

Listens on `http://localhost:8080` by default. Health: `GET /healthz`, `GET /readyz` (no auth).

## Excel import (competitors)

Import uses the first sheet of an `.xlsx` file. Row 1 = header; data from row 2.

| Column (any case) | Required | Description |
|-------------------|----------|-------------|
| **Name** | Yes | Full name |
| **Role** | Yes | `lead`, `follow`, or `solo` |
| **Email** | No | |
| **Number** | No | Unique per competition if set |
| **Partner Name** | No | For fixed partner: match names to form pairs |

## MVP limitations

- Coordinators use JWT login; judges do not have separate logins (scores entered by coordinator flow).
- No payments or multi-tenant billing.
- Export formats may be minimal; extend as needed for your events.
