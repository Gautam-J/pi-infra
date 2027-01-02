# Update to version 4.4: his newest Chess.com games, and a search for analyses

For the session on the Pi that installed version 4.3 (source at
`Gautam-J/chess-review` 25395d7). Gautam asked on Jan 2 for two things: his
Chess.com game of that day did not come in, and a search box in the Analysis tab.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, one restart
of `chess-review.service`, and the source in `~/chess-review`. **No migration.**
The new version looks for games when it starts, so it adds his game of Jan 2 and
reviews it, as for any new game. Nothing else that is stored changes. Do not
queue or repeat a review yourself; one that runs at the restart starts again.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v44                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v44
cd ~/chess-review-v44/chess-review
test -e READY-v4.4 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only these, and if it
names more, stop, and say what:

- `README.md`, `UPDATE.md`
- `internal/chesscom`: `chesscom.go`, `chesscom_test.go` (new)
- `internal/store/analyses.go`, `internal/web/web_test.go`, `internal/worker/worker_test.go`
- `web/src`: `api.ts`, `styles.css`, `search.ts` and `search.test.ts` (new), `screens/Analyses.tsx`

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v44-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
state() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select (select count(*) || '/' || coalesce(md5(string_agg(concat_ws('|', id, name, version, doc::text), ';' order by id)), '') from chess.analyses), (select count(*) from chess.attempts), (select count(*) from chess.reviews where status = 'done')"; }
state                                     # write it down
games() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select count(*) filter (where played_at < '2027-01-01'), count(*) filter (where played_at >= '2027-01-01') from chess.games where source = 'chesscom'"; }
games                                     # 137|0 on Jan 2
```

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v43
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
sudo grep -ac 'Search by title or details' /usr/local/bin/chess-review    # 1 or more: the search is in it
games                                     # the first number as before, the second 1 or more: his game came in
state                                     # as in step 2, and one more review for each new game once it is done
```

If the second number of `games` is still 0, wait a minute and look for a `WARN
import failed` in the journal. Say what it says, and do not change anything for it.

## Undo

The new game stays, also with the old version.

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v43 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v44/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `fix: months that the list of Chess.com does not have yet, and a search for analyses`, push `main`, and
`rm -r ~/chess-review-v44`.
