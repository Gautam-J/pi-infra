#!/bin/bash
# Nightly backup into one restic repository in Backblaze B2: a pg_dumpall of
# the Supabase Postgres (canvas, outline, postgres), the Vault key, the files
# of Outline, Supabase Storage, ntfy and chronicle, the monitoring data, and the config
# and .env files of each stack. Runs as root (backup.service): the Docker
# volumes and the monitoring data are not readable by gautam.
# Needs RESTIC_PASSWORD and the B2 settings in .env.
# Needs restic 0.17.0 or newer to tell "no repository" (exit 10) from other
# errors; with an older restic, a missing repository makes the run fail.
set -euo pipefail

cd "$(dirname "$(readlink -f "$0")")"
set -a; . ./.env; set +a
export RESTIC_REPOSITORY="s3:https://$B2_ENDPOINT/$B2_BUCKET/restic"
# The Pi is on Wi-Fi: an unthrottled upload filled the link, DNS timed out
# and the Pi stopped answering (6 Dec). 1 MiB/s over 2 connections leaves room.
restic() { command restic --limit-upload 1024 -o s3.connections=2 "$@"; }
home=/home/gautam
vol=/var/lib/docker/volumes

dump_dir=/var/backups/pi/dump
install -d -m 700 "$dump_dir"

# Name the step that failed, so the journal (and the ntfy alert from
# OnFailure=notify@) says where the run stopped.
step="start"
on_exit() {
    local rc=$?
    rm -f "$dump_dir/supabase.sql.gz" "$dump_dir/auth-data.sql.gz"
    if [ "$rc" -ne 0 ]; then
        echo "backup.sh FAILED at step: $step (exit $rc)" >&2
    fi
}
trap on_exit EXIT

# Dump to a file first, so a failed dump never becomes a snapshot.
step="pg_dumpall"
docker exec supabase-db pg_dumpall -U supabase_admin | gzip > "$dump_dir/supabase.sql.gz"
# A dump that stops early still gives a valid gzip file; pg_dumpall writes
# this line at the end only.
gzip -dc "$dump_dir/supabase.sql.gz" | tail -n 5 | grep -q 'PostgreSQL database cluster dump complete' \
    || { echo "pg_dumpall output is incomplete" >&2; exit 1; }

# Auth rows on their own, data only. A fresh supabase/postgres image starts
# with an older auth schema, so these rows are loaded after GoTrue has
# migrated it (see RESTORE.md). COPY lists column names, so it loads into
# the same or a newer auth schema.
step="auth data dump"
docker exec supabase-db pg_dump -U supabase_admin -d postgres --data-only \
    --schema=auth --exclude-table=auth.schema_migrations \
    | gzip > "$dump_dir/auth-data.sql.gz"

# Only a missing repository may be created, and only on purpose. Any other
# error (a 403 from a B2 cap, a bad key, no network, a wrong password) stops
# the run instead of reaching restic init.
step="check repository"
rc=0
restic cat config >/dev/null || rc=$?
case "$rc" in
    0) ;;
    10)
        if [ "${RESTIC_ALLOW_INIT:-0}" = 1 ]; then
            step="restic init"
            restic init
        else
            echo "No restic repository at $RESTIC_REPOSITORY." >&2
            echo "If this is a new bucket, run 'restic init' once by hand, or run once with RESTIC_ALLOW_INIT=1." >&2
            exit 1
        fi
        ;;
    12) echo "restic: wrong password for $RESTIC_REPOSITORY" >&2; exit 1 ;;
    *)  echo "restic cannot read $RESTIC_REPOSITORY (exit $rc); not initialising. Check the B2 key, caps and network." >&2; exit 1 ;;
esac

step="restic backup"
restic backup --tag nightly \
    "$dump_dir" \
    "$vol/outline_outline-data/_data" "$vol/infra_ntfydata/_data" \
    "$vol/supabase_db-config/_data" \
    /var/lib/chronicle /var/lib/pi-monitoring /etc/cloudflared \
    "$home/supabase" "$home/outline" "$home/pi-infra/.env" "$home/secrets" \
    "$home/excalidraw-canvas/deploy/.env" "$home/chronicle/deploy/.env" \
    --exclude "$home/supabase/volumes/db/data" \
    --exclude /var/lib/pi-monitoring/grafana/plugins

step="restic forget/prune"
restic forget --tag nightly --keep-daily 7 --keep-weekly 4 --keep-monthly 12 --prune
step="done"
