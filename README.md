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
