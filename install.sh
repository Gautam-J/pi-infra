#!/bin/bash
# Installs pi-infra on the Pi: data folders, systemd units, the notify
# command, the crontab, then starts the containers. Safe to run again.
# Needs .env (see .env.example) and the Supabase stack (~/supabase) running.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
[ -f .env ] || { echo "make .env first: cp .env.example .env && chmod 600 .env" >&2; exit 1; }

# The services run as uid 1000 and write here.
for d in grafana loki node-exporter prometheus tempo; do
    sudo install -d -m 700 -o 1000 -g 1000 "/var/lib/pi-monitoring/$d"
done
mkdir -p "$HOME/logs"

for u in systemd/*; do sudo ln -sfn "$PWD/$u" /etc/systemd/system/; done
sudo systemctl daemon-reload
sudo systemctl enable --now pi-textfile.timer backup.timer
sudo ln -sfn "$PWD/notify.sh" /usr/local/bin/notify

crontab cron/crontab
docker compose up -d
