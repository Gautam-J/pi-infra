# Deploy to the Pi

For a session that knows nothing of how this app was made. Do the steps in
order. Each says how to check it and how to undo it. **Stop at the first check
that fails**, undo that step, and write down where you stopped.

What it changes on the Pi, and nothing else: the package `stockfish`; a schema
`chess` and a role `chess_review` in the Supabase Postgres; the binary
`/usr/local/bin/chess-review`; the unit `chess-review.service` on
`127.0.0.1:8700`; one Access application, one DNS record and one tunnel rule
for `chess.neoquant.trade`; one restart of `cloudflared`; the folder
`~/chess-review`. It needs **no puzzle file**: the app gets puzzles from the
Lichess API in small batches, so skip the 300 MB download.

Rules for the whole deploy:

- Never print a secret, and never type one into a command line. The scripts
  here read them from files.
- Change no other service. Do not edit `~/pi-infra`, `~/supabase` or
  `~/lifeos-admin`.
- Do not install Go or Node: the binary for the Pi is in `release/`.

## Get this folder

`~/pi-infra` is live: units and scripts link into it. **Never switch its
branch.** Take the folder out beside it, and work from there until step 1 is
done:

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-src                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-src
cd ~/chess-review-src/chess-review
```

## 0. Look first

```bash
uname -m                                  # aarch64
test -e READY && echo ready               # in this folder
df -h / | tail -1                         # 1 GB free or more
free -m | sed -n 2p                       # "available" 700 or more
ss -ltn '( sport = :8700 )' | tail -n +2  # nothing: the port is free
docker ps --format '{{.Names}} {{.Status}}' | grep supabase-db   # healthy
systemctl is-active cloudflared           # active
systemctl list-timers backup.timer --no-pager   # not running in the next 15 minutes
```

If port 8700 is taken, choose the next free one, and use it in
`deploy/.env` (`CHESS_LISTEN`), in the tunnel rule and in the checks.

If the nightly backup is running (`systemctl is-active backup.service` says
`activating`), wait until it is over.

## 1. The source, in its own repository

Gautam asked for a private repository of its own.

```bash
mkdir ~/chess-review                      # must not exist yet
cp -a . ~/chess-review/ && cd ~/chess-review
rm -f READY && mv release ~/chess-review-release
git init -b main && git add -A && git status --short | head
```

`git status` must list no `.env`, no `web/dist`, no `web/node_modules` and no
`release`. Commit as `feat: chess game review and coach`, create the **private**
repository `Gautam-J/chess-review`, and push `main`. If creating it is not
possible, go on without it and say so at the end.

Undo: delete `~/chess-review` and `~/chess-review-release`, which only this
step made. `~/chess-review-src` still has everything.

## 2. The binary

```bash
cd ~/chess-review-release && sha256sum -c SHA256SUMS
gunzip -k chess-review-linux-arm64.gz
sudo install -m 0755 chess-review-linux-arm64 /usr/local/bin/chess-review
chess-review 2>&1 | head -1               # usage: chess-review <command>
```

Undo: `sudo rm /usr/local/bin/chess-review`.

## 3. Stockfish

```bash
sudo apt-get update && sudo apt-get install -y stockfish
chess-review engine
```

The last line gives the speed and the time for a usual game. Up to 10 minutes
is fine: the reviews run in the background. If it says more than 10 minutes,
halve `CHESS_NODES` and `CHESS_DEEP_NODES` in `deploy/.env` in step 5.

Undo: `sudo apt-get remove stockfish`.

## 4. The Access application, before anything is reachable

Work as for the releases of lifeos-admin: with the Cloudflare API token that is
in Supabase Vault as `cloudflare/api_token`. Read it into a shell variable or a
file of mode 600 for these calls only, pass it to `curl` with `-H @file`, and
never print it. If the token is missing or lacks the right (403), **do not look
for a different one**: do steps 5 to 8, skip 9, and tell Gautam what is left.

1. Find the account: `GET https://api.cloudflare.com/client/v4/accounts`.
2. `GET /accounts/{account}/access/apps`. There must be no application for
   `chess.neoquant.trade` yet. Note `allowed_idps` and `session_duration` of
   the one named "LifeOS admin", and read its policies:
   `GET /accounts/{account}/access/apps/{id}/policies`. Take Gautam's email
   address from its allow policy. That address and no other goes in below.
3. `POST /accounts/{account}/access/apps`:

   ```json
   {
     "name": "Chess review",
     "type": "self_hosted",
     "domain": "chess.neoquant.trade",
     "session_duration": "730h",
     "allowed_idps": ["<as LifeOS admin>"],
     "policies": [
       {"name": "Allow Gautam", "decision": "allow", "precedence": 1,
        "include": [{"email": {"email": "<his address>"}}]}
     ]
   }
   ```

4. Read the application and its policies again. Exactly one policy: allow, one
   email address, no `everyone`, no bypass. `aud` is the audience tag: 64 hex
   characters. It is no secret.

Undo: `DELETE /accounts/{account}/access/apps/{id}` of this new application.

## 5. Settings

```bash
cd ~/chess-review
deploy/init-env.sh <audience tag>         # writes deploy/.env, mode 600
grep -c '^CHESS_.*=.' deploy/.env         # 14 or more
```

It makes a new password for the role, and reads the one of `supabase_admin`
from `~/supabase/.env`. It prints neither.

Undo: `rm ~/chess-review/deploy/.env`.

## 6. Backup, then the database

```bash
mkdir -p ~/backups && f=~/backups/before-chess-review-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -Fc > "$f" )
ls -lh "$f"                               # several MB
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA'   # 50 or more
docker exec supabase-db psql -U supabase_admin -d postgres -Atc \
  "select to_regnamespace('chess') is null, not exists (select 1 from pg_roles where rolname = 'chess_review')"
```

The last line must be `t|t`: neither is there yet. Then:

```bash
deploy/create-role.sh                     # the role chess_review is ready
( set -a; . deploy/.env; set +a; chess-review migrate --live )
```

It prints `applied 1` and `applied 2`. Check that the role reaches its own
schema and nothing of the rest:

```bash
docker exec supabase-db psql -U supabase_admin -d postgres -Atc "
  select has_table_privilege('chess_review', 'chess.games', 'insert'),
         has_table_privilege('chess_review', 'public.todos', 'select'),
         has_schema_privilege('anon', 'chess', 'usage'),
         (select count(*) from pg_tables where schemaname = 'chess')"
```

It must print `t|f|f|8`.

Undo (nothing else uses the schema):

```bash
( set -a; . deploy/.env; set +a; chess-review migrate down --live; chess-review migrate down --live )
docker exec supabase-db psql -U supabase_admin -d postgres -v ON_ERROR_STOP=1 \
  -c 'drop table chess.goose_db_version' -c 'drop schema chess' \
  -c 'revoke connect on database postgres from chess_review' -c 'drop role chess_review'
```

`drop schema` without `cascade` fails if anything is left in it. Then stop and
look. The backup file is for a disaster only: do not restore it over the live
database for a problem in this schema.

## 7. The service

```bash
sudo install -m 0644 deploy/chess-review.service /etc/systemd/system/chess-review.service
sudo systemctl daemon-reload
sudo systemctl enable --now chess-review
sleep 20
systemctl is-active chess-review
journalctl -u chess-review -n 20 --no-pager
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/                                    # 403
curl -s -o /dev/null -w '%{http_code}\n' -H 'Cf-Access-Jwt-Assertion: x' http://127.0.0.1:8700/     # 403
```

The journal shows `chess-review is listening`, then
`games imported source=lichess new=8` and `source=chesscom new=137` (or a few
more), and no `ERROR`. `ss -ltn` shows the port on `127.0.0.1` only.

Undo: `sudo systemctl disable --now chess-review`, delete
`/etc/systemd/system/chess-review.service`, `sudo systemctl daemon-reload`.

## 8. Watch the first reviews

For ten minutes, look each two minutes or so:

```bash
docker exec supabase-db psql -U supabase_admin -d postgres -Atc \
  "select status, count(*) from chess.reviews group by 1"
systemctl show chess-review -p MemoryCurrent -p CPUUsageNSec
cat /sys/class/thermal/thermal_zone0/temp; vcgencmd get_throttled; free -m | sed -n 2p
systemctl is-active lifeos-admin cloudflared docker
```

At least one review must become `done`, none `failed`. The service must stay
under 500 MB, "available" memory over 300 MB, and the other services active.
`MemoryCurrent=[not set]` means that this kernel has no memory limits for
services (Raspberry Pi OS needs `cgroup_enable=memory` for them). Do not change
the boot settings: the app also waits by itself when memory is short. Say it at
the end.

If the Pi goes over 75 degrees or throttles, set `CHESS_MAX_TEMP=60` in
`deploy/.env` and restart the service. If other services suffer, stop
`chess-review` and leave it stopped.

## 9. The address

Only when step 4 is complete and step 7 answers 403.

```bash
sudo cp -a /etc/cloudflared/config.yml /etc/cloudflared/config.yml.before-chess-$(date +%F)
```

In `/etc/cloudflared/config.yml`, add this **before** the last rule (the one
that is only `service: http_status:404`), with the audience tag of step 4:

```yaml
  - hostname: chess.neoquant.trade
    service: http://127.0.0.1:8700
    originRequest:
      access:
        required: true
        teamName: aged-breeze-aafb
        audTag:
          - <AUD>
```

Check it before the restart:

```bash
sudo cloudflared --config /etc/cloudflared/config.yml tunnel ingress validate                        # OK
sudo cloudflared --config /etc/cloudflared/config.yml tunnel ingress rule https://chess.neoquant.trade    # the new rule
sudo cloudflared --config /etc/cloudflared/config.yml tunnel ingress rule https://lifeos.neoquant.trade   # its old rule
sudo diff /etc/cloudflared/config.yml.before-chess-* /etc/cloudflared/config.yml                      # only the new lines
```

The DNS record is a proxied `CNAME` from `chess` to the same
`<tunnel id>.cfargotunnel.com` that `lifeos` has. Make it with the API
(`POST /zones/{zone}/dns_records`), after a look that there is no record for
`chess.neoquant.trade` yet. Then restart the tunnel once. If this session
itself is reached through the tunnel, it drops for a few seconds.

```bash
sudo systemctl restart cloudflared && sleep 10 && systemctl is-active cloudflared
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/          # 302, to the login of Access
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/api/games # 302 or 401
curl -s -o /dev/null -w '%{http_code}\n' https://lifeos.neoquant.trade/         # 302, as before
```

A `200` on `chess.neoquant.trade` without a login means that Access does not
guard it: undo this step at once.

Undo: put the copy of `config.yml` back, restart `cloudflared`, check
`lifeos.neoquant.trade`, and delete the new DNS record.

## 10. At the end

- `rm -r ~/chess-review-release ~/chess-review-src`, and delete the file with the API token, if you
  made one.
- Report: what is done, the address, how many games are imported and reviewed,
  the time for a game, the highest temperature you saw, and anything skipped.
- Gautam opens `https://chess.neoquant.trade` on his phone, signs in with the
  code from his mail, and can add it to the Home Screen.

## Later

- **New version:** build with `make arm64` (or `make build` on the Pi), back up
  as in step 6 if there is a new migration, `chess-review migrate --live`,
  install the binary, `sudo systemctl restart chess-review`.
- The nightly backup of pi-infra dumps the whole Postgres server, so the games
  are in it. `deploy/.env` is not; `deploy/init-env.sh` makes it again.
- `scripts/health_check.sh` of pi-infra does not know this service yet.
