#!/bin/bash
# Nightly backup into one restic repository in Backblaze B2: a pg_dumpall of
# the Supabase Postgres (canvas, outline, postgres), the Vault key, the files
# of Outline, Supabase Storage, ntfy and chronicle, the monitoring data, and the config
# and .env files of each stack. Runs as root (backup.service): the Docker
# volumes and the monitoring data are not readable by gautam.
# Needs RESTIC_PASSWORD and the B2 settings in .env.
set -euo pipefail

cd "$(dirname "$(readlink -f "$0")")"
set -a; . ./.env; set +a
export RESTIC_REPOSITORY="s3:https://$B2_ENDPOINT/$B2_BUCKET/restic"
home=/home/gautam
vol=/var/lib/docker/volumes

dump_dir=/var/backups/pi/dump
install -d -m 700 "$dump_dir"
trap 'rm -f "$dump_dir/supabase.sql.gz"' EXIT

# Dump to a file first, so a failed dump never becomes a snapshot.
docker exec supabase-db pg_dumpall -U supabase_admin | gzip > "$dump_dir/supabase.sql.gz"
# A dump that stops early still gives a valid gzip file; pg_dumpall writes
# this line at the end only.
gzip -dc "$dump_dir/supabase.sql.gz" | tail -n 5 | grep -q 'PostgreSQL database cluster dump complete' \
    || { echo "pg_dumpall output is incomplete" >&2; exit 1; }

# The first run makes the repository.
restic cat config >/dev/null 2>&1 || restic init

restic backup --tag nightly \
    "$dump_dir" \
    "$vol/outline_outline-data/_data" "$vol/infra_ntfydata/_data" \
    "$vol/supabase_db-config/_data" \
    /var/lib/chronicle /var/lib/pi-monitoring /etc/cloudflared \
    "$home/supabase" "$home/outline" "$home/pi-infra/.env" "$home/secrets" \
    "$home/excalidraw-canvas/deploy/.env" "$home/chronicle/deploy/.env" \
    --exclude "$home/supabase/volumes/db/data" \
    --exclude /var/lib/pi-monitoring/grafana/plugins

restic forget --tag nightly --keep-daily 7 --keep-weekly 4 --keep-monthly 12 --prune
