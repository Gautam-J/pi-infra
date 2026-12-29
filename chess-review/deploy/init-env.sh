#!/bin/bash
# Writes deploy/.env: init-env.sh <audience tag of the Access application>
# It makes a new database password, and reads the one of supabase_admin from
# ~/supabase/.env. It prints no secret. It refuses to replace a deploy/.env.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
aud="${1:?usage: init-env.sh <audience tag>}"
[[ "$aud" =~ ^[0-9a-f]{64}$ ]] || { echo "the audience tag must be 64 hex characters" >&2; exit 1; }
[ ! -e .env ] || { echo "deploy/.env is there already; move it away first" >&2; exit 1; }
supabase_env="${SUPABASE_ENV:-$HOME/supabase/.env}"
umask 077
AUD="$aud" SUPABASE_ENV="$supabase_env" python3 -I - <<'PY'
import os, re, secrets, urllib.parse
admin = None
for line in open(os.environ["SUPABASE_ENV"]):
    m = re.match(r"\s*POSTGRES_PASSWORD=(.*)$", line)
    if m:
        admin = m.group(1).strip()
        if len(admin) > 1 and admin[0] == admin[-1] and admin[0] in "'\"":
            admin = admin[1:-1]
if not admin:
    raise SystemExit("no POSTGRES_PASSWORD in " + os.environ["SUPABASE_ENV"])
own = secrets.token_hex(24)
url = "postgres://%s:%s@127.0.0.1:5432/postgres?sslmode=disable"
values = {
    "CHESS_DATABASE_URL": url % ("chess_review", own),
    "CHESS_DB_PASSWORD": own,
    "CHESS_MIGRATE_DATABASE_URL": url % ("supabase_admin", urllib.parse.quote(admin, safe="")),
    "CHESS_AUD": os.environ["AUD"],
}
out = []
for line in open(".env.example"):
    key = line.split("=", 1)[0]
    out.append(f"{key}={values[key]}\n" if key in values else line)
with open(".env", "x") as f:
    f.writelines(out)
PY
chmod 600 .env
echo "deploy/.env is ready"
