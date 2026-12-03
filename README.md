# pi-infra

The shared services of the Pi, in one Compose project (`infra`):
ntfy, Prometheus, node-exporter, Grafana, Loki, Tempo, the OTel collector,
and postgres-test (in-memory, for the tests of excalidraw-canvas).

The real data is in Supabase (`~/supabase`). Grafana joins its network
`supabase_default`, so start Supabase first.

- `./install.sh` sets up a fresh Pi: data folders, units, `notify`, the crontab, the containers.
- `docker compose up -d` starts the services. Secrets: `.env` (see `.env.example`).
- Data of the monitoring stack: `/var/lib/pi-monitoring`.
- `notify.sh` posts to ntfy; `/usr/local/bin/notify` links to it.
- `systemd/notify@.service`: the `OnSuccess=`/`OnFailure=` target of other units.
- `systemd/pi-textfile.timer`: writes Pi facts for node-exporter each minute.
- Dashboards: `dashboards/*.json`, provisioned into the Grafana folder "Pi".
- `scripts/`: throttle and CPU temperature alerts (every 5 minutes) and the
  health check after a reboot. `cron/crontab` runs them; logs go to `~/logs`.

## Backup

`systemd/backup.timer` runs `backup.sh` each night at 03:30 IST, as root.
It puts one snapshot into the restic repository `s3:https://$B2_ENDPOINT/$B2_BUCKET/restic`:

- a `pg_dumpall` of the Supabase Postgres (canvas, outline, postgres);
- the `auth` rows again, data only (`auth-data.sql.gz`), for the Auth restore in [RESTORE.md](RESTORE.md);
- the Vault key `pgsodium_root.key` (volume `supabase_db-config`): without it, nobody can decrypt the Vault secrets in the dump;
- the files of Outline, Supabase Storage, ntfy and chronicle;
- `/var/lib/pi-monitoring` (no Grafana plugins), `/etc/cloudflared`;
- `~/supabase` (no raw database folder), `~/outline`, and the `.env` files.

It keeps 7 daily, 4 weekly and 12 monthly snapshots. ntfy gets the result (topic `pi-units`).
It never creates the repository by itself: if restic (0.17 or newer) says there is none, the run fails;
run `restic init` once by hand, or once with `RESTIC_ALLOW_INIT=1`. Any other restic error also fails the run,
and the ntfy alert names the step that failed.
Keep `RESTIC_PASSWORD` off the Pi too: without it the backup cannot be read.

`sudo ./restore-test.sh` loads the newest dump into a scratch Postgres container and counts rows.
[RESTORE.md](RESTORE.md) covers restoring Supabase Auth onto a fresh image.
