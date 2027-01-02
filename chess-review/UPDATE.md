# Update to version 4.9: a position from a picture, and his ratings in Insights

For the session on the Pi that installed version 4.8 (source at
`Gautam-J/chess-review` 7501257). Gautam picked on Jan 2 that the app reads a
position from a picture "in my browser", and asked to "show my latest chess.com
and lichess ratings as a metric card under the insights tab".
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: migration 6 (two new columns in `chess.sync_state`),
the binary `/usr/local/bin/chess-review`, one restart of `chess-review.service`,
and the source in `~/chess-review`. The pictures are read in his browser, so the
Pi does no work for them. With each import the service asks each site once more,
for his ratings. Do not queue or repeat a review; one that runs at the restart
starts again.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v49                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v49
cd ~/chess-review-v49/chess-review
test -e READY-v4.9 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only these, and if it
names more, stop, and say what:

- `README.md`, `UPDATE.md`
- `migrations`: `00006_ratings.sql` (new)
- `internal/chesscom`: `chesscom.go`; `internal/lichess`: `lichess.go`
- `internal/insights`: `insights.go`, `ratings.go` (new), `ratings_test.go` (new)
- `internal/store`: `insights.go`, `ratings.go` (new), `ratings_test.go` (new)
- `internal/web`: `web.go`; `internal/worker`: `worker.go`, `rating_test.go` (new)
- `web`: `tsconfig.app.json`; `web/src`: `App.tsx`, `api.ts`, `styles.css`, `picture` (new folder)
- `web/src/components`: `Pictures.tsx` (new)
- `web/src/screens`: `Analyses.tsx`, `Insights.tsx`, `Picture.tsx` (new), `SetUp.tsx`

The two `.onnx` files in `web/src/picture` are models of fenshot (MIT). Their
checksums are in the `README.md` there:

```bash
(cd web/src/picture && grep -E '^[0-9a-f]{64}' README.md | sha256sum -c)   # OK, OK
```

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v49-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
q() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "$1"; }
state() { q "select (select count(*) || '/' || coalesce(md5(string_agg(concat_ws('|', id, name, version, doc::text), ';' order by id)), '') from chess.analyses), (select count(*) from chess.attempts), (select count(*) from chess.games), (select count(*) from chess.reviews where status = 'done'), (select max(version_id) from chess.goose_db_version)"; }
state                                     # write it down; the last number is 5
```

## 3. Install

The running version does not mind the new columns, so they come first:

```bash
( set -a; . ~/chess-review/deploy/.env; set +a; release/chess-review-linux-arm64 migrate --live )   # applied 6
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v48
sudo install -m 0755 release/chess-review-linux-arm64 /usr/local/bin/chess-review
sudo systemctl restart chess-review
sleep 20
```

## 4. Check

```bash
systemctl is-active chess-review                                          # active
journalctl -u chess-review --since -1min --no-pager                       # "listening", no ERROR
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/           # 403
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/    # 302, to the login
sudo grep -ac 'Position from a picture' /usr/local/bin/chess-review       # 1 or more: the new page is in it
q "select source, ratings from chess.sync_state order by 1"               # both sites, with his rapid rating; a minute after the start at most
state                                     # as in step 2, with 6 at the end, unless he used the app or played since
```

If a site did not answer about ratings, the log has `no ratings` and that row
says `[]`. That is no reason to undo: the next import, 30 minutes later, asks
again, and the card shows the rating of his newest rated game until then.

## Undo

Only the binary goes back. The two columns stay: version 4.8 does not see them.

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v48 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v49/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: a position from a picture, and his ratings in Insights`,
push `main`, and `rm -r ~/chess-review-v49`.
