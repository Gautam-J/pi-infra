# Update to version 4.1: a coach that goes by his level and his newest games

For the session on the Pi that installed version 4 (source at
`Gautam-J/chess-review` 549d539). It fixes
three things in the coach that Gautam said yes to on Jan 2: puzzles start near
his rating, mistakes of recent games come first, and a try counts for the theme
that the puzzle came for.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, one restart
of `chess-review.service`, and the source in `~/chess-review`. **No migration,
and no change to what is stored**: his tries, the repeat dates, games, reviews,
studies and analyses stay. Do not queue or repeat a review; one that runs at
the restart starts again.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v41                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v41
cd ~/chess-review-v41/chess-review
test -e READY-v4.1 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only `README.md`,
`UPDATE.md`, `session.go` and `session_test.go` in `internal/coach`,
`internal/repair/repair_test.go`, `internal/store/practice.go`, the new
`internal/store/practice_test.go`, `web.go` and `web_test.go` in `internal/web`,
`internal/worker/worker_test.go`, and in `web/src`: `api.ts`,
`screens/Coach.tsx`, `screens/Practice.tsx`. If it names more, stop, and say
what.

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v41-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
state() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select (select count(*) || '/' || count(*) filter (where solved) from chess.attempts), (select md5(string_agg(concat_ws(',', game_id, ply, stage, due_on), ';' order by game_id, ply)) from chess.mistakes), (select count(*) from chess.line_attempts), (select count(*) from chess.analyses), (select count(*) from chess.reviews where status = 'done')"; }
state                                     # write it down
```

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v4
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
sudo grep -ac 'The newest ones count most' /usr/local/bin/chess-review    # 1 or more: the new coach is in it
state                                     # as in step 2; only more if he practised or played since
```

## Undo

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v4 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v41/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: coach by his level and his newest games`, push `main`, and
`rm -r ~/chess-review-v41`.
