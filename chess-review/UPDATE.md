# Update to version 3

For the session on the Pi that installed the version before (source at
`Gautam-J/chess-review` 08ee25a, Stockfish 19, top 3 lines). Version 3 adds the
repertoire: his Lichess studies, gaps, drills, and where a game left his lines.
It is built on that source, so nothing of it is lost. **Stop at the first check
that fails**, undo, and write down where you stopped.

What it changes on the Pi, and nothing else: five new tables in the schema
`chess` (migration 4), the binary `/usr/local/bin/chess-review`, one restart of
`chess-review.service`, and the source in `~/chess-review`.

- The migration only adds. No row or column that is there now changes, and the
  version before works with the new tables too.
- **Do not clear, queue or repeat a review.** The re-review of all games goes
  on. The one that runs at the restart starts again; no other is touched.
- His practice history stays: `chess.mistakes` and `chess.attempts` are not
  touched.
- The unit file, `deploy/.env`, Stockfish, Cloudflare, the tunnel, the boot
  settings and every other service stay as they are.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v3                   # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v3
cd ~/chess-review-v3/chess-review
test -e READY-v3 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz && chmod +x chess-review-linux-arm64)
```

It must say `ready` and `OK`. Else stop.

## 2. Look first

```bash
systemctl is-active chess-review          # active
systemctl is-active backup.service        # not "activating": wait until a backup is over
q() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "$1"; }
q "select status, count(*) from chess.reviews group by 1 order by 1"
q "select (select count(*) from chess.games), (select count(*) from chess.attempts), (select sum(stage) from chess.mistakes), (select max(version_id) from chess.goose_db_version)"
```

Write both answers down. The last number must be 3.

## 3. Backup, then the tables

```bash
mkdir -p ~/backups && f=~/backups/before-chess-v3-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
ls -lh "$f" && docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA'     # 8
( set -a; . ~/chess-review/deploy/.env; set +a; release/chess-review-linux-arm64 migrate --live )
```

The last line must be `applied 4`, and nothing else. Then:

```bash
q "select has_table_privilege('chess_review', 'chess.studies', 'insert'), has_table_privilege('chess_review', 'public.todos', 'select'),
     has_schema_privilege('anon', 'chess', 'usage'), (select count(*) from pg_tables where schemaname = 'chess')"
```

It must print `t|f|f|13`.

## 4. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v2
sudo install -m 0755 release/chess-review-linux-arm64 /usr/local/bin/chess-review
sudo systemctl restart chess-review
sleep 60
```

## 5. Check

```bash
systemctl is-active chess-review                                                    # active
journalctl -u chess-review --since -2min --no-pager                                 # "listening", three times "study fetched", no ERROR
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/                     # 403
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/api/repertoire       # 403
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/              # 302, to the login
q "select name, length(pgn) > 100 from chess.studies where gone_at is null"         # his studies, 3 or more, each t
q "select count(*), count(*) filter (where ideas <> '[]') from chess.position_ideas"  # both grow to about 40 in two minutes
systemctl show chess-review -p MemoryCurrent; ps -C chess-review -o rss=            # the app itself under 250000 (KB)
systemctl is-active lifeos-admin cloudflared docker                                 # active, three times
```

Run the two queries of step 2 again. The games, attempts and stages are the
same or higher, and no review went back from `done` to `queued`. After ten
minutes `done` has grown, unless all are done already, and none is `failed`.

## Undo

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v2 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

Leave the new tables: the version before does not look at them, and his drill
progress is in them. Only if Gautam wants them gone:
`release/chess-review-linux-arm64 migrate down --live`, with the settings as in
step 3. It must print `reverted 4`.

## 6. The source

```bash
cd ~/chess-review && git status --short   # look: is there anything of your own that is not committed?
tar -C ~/chess-review-v3/chess-review --exclude=./release --exclude=./READY-v3 -cf - . | tar -xf -
git status --short
```

If the first `git status` lists changes, commit them on their own first, and
look at `git diff` afterwards, so that none is lost. The second one must list
no `.env`, `web/dist` or `release`. Commit as
`feat: repertoire from Lichess studies, with gaps and drills`, and push `main`.

## 7. At the end

- `rm -r ~/chess-review-v3`. Leave `/usr/local/bin/chess-review.v2` there: it
  is the way back. `chess-review.v1` can stay too.
- Report: installed or undone, the numbers of step 2 before and after, how many
  studies came in, and anything skipped.
