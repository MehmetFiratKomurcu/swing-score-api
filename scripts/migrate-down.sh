#!/usr/bin/env bash
# Rollback initial schema (run from swing-score-api or swing-score).
set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
API_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
MIGRATIONS_DIR="$API_DIR/migrations"
CONTAINER="${SWINGSCORE_POSTGRES_CONTAINER:-swingscore-postgres}"

docker exec -i "$CONTAINER" psql -U swingscore -d swingscore -v ON_ERROR_STOP=1 < "$MIGRATIONS_DIR/000001_initial_schema.down.sql"
echo "Rollback done."
