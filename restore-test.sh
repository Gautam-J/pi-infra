#!/bin/bash
# Restore test: loads the dump of the newest snapshot into a scratch
# container of the Supabase Postgres image, then counts rows in the main
# tables. Changes nothing of the live stack. Runs as root (sudo).
set -euo pipefail

cd "$(dirname "$(readlink -f "$0")")"
set -a; . ./.env; set +a
export RESTIC_REPOSITORY="s3:https://$B2_ENDPOINT/$B2_BUCKET/restic"
image=$(docker inspect -f '{{.Config.Image}}' supabase-db)
work=$(mktemp -d)
name=restore-test-$$
trap 'docker rm -f "$name" >/dev/null 2>&1; rm -rf "$work"' EXIT

restic restore latest --tag nightly --target "$work" --include /var/backups/pi/dump
dump=$work/var/backups/pi/dump/supabase.sql.gz

docker run -d --name "$name" -e POSTGRES_PASSWORD=restore-test "$image" >/dev/null
until docker exec "$name" pg_isready -U postgres -h 127.0.0.1 -q; do sleep 2; done
sleep 5  # the image runs its init scripts, then restarts the server once
until docker exec "$name" pg_isready -U postgres -h 127.0.0.1 -q; do sleep 2; done

# The image already has the Supabase roles and schemas, so a part of the
# dump fails with "already exists". Those errors are expected; the counts
# below are the test.
gzip -dc "$dump" | docker exec -i "$name" psql -U supabase_admin -d postgres -q >/dev/null 2>"$work/errors.txt" || true
echo "psql errors (expected: already exists): $(wc -l < "$work/errors.txt")"
q() { docker exec "$name" psql -U supabase_admin -d "$1" -Atc "$2"; }
echo "canvas.drawings:   $(q canvas 'select count(*) from drawings')"
echo "outline.documents: $(q outline 'select count(*) from documents')"
echo "postgres.todos:    $(q postgres 'select count(*) from public.todos')"
