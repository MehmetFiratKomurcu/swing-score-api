#!/usr/bin/env bash
# Run schema migration (Docker Postgres for local dev).
# Usage: from swing-score-api: ./scripts/migrate-up.sh
set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
MIGRATIONS_DIR="$API_DIR/migrations"
CONTAINER="${SWINGSCORE_POSTGRES_CONTAINER:-swingscore-postgres}"

if ! docker exec "$CONTAINER" psql -U swingscore -d swingscore -c "SELECT 1" >/dev/null 2>&1; then
  echo "Container $CONTAINER is not running or not reachable. Start it with: cd swing-score && docker compose up -d"
  exit 1
fi

echo "Applying migrations/000001_initial_schema.up.sql ..."
docker exec -i "$CONTAINER" psql -U swingscore -d swingscore -v ON_ERROR_STOP=1 < "$MIGRATIONS_DIR/000001_initial_schema.up.sql"
echo "Done."
