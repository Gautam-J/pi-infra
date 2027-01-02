# Update to version 4.6: reviews of games between others

For the session on the Pi that installed version 4.5 (source at
`Gautam-J/chess-review` e008e88). Gautam asked on Jan 2 to have games of other
people reviewed like his own, from the Analysis tab, without an effect on Games,
Insights, Coach and Repertoire.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, one restart
of `chess-review.service`, and the source in `~/chess-review`. **No migration,
and no change to what is stored.** Do not queue or repeat a review; one that runs
at the restart starts again. Do not paste a game to test it: he does that.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v46                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v46
cd ~/chess-review-v46/chess-review
test -e READY-v4.6 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only these, and if it
names more, stop, and say what:

- `README.md`, `UPDATE.md`
- `internal`: `chess/pgn.go`, `store/store.go`, `worker/worker.go`, `worker/worker_test.go`, `web/web.go`, `web/web_test.go`, `web/others_test.go` (new)
- `web/src`: `api.ts`, `styles.css`, `tags.ts`, `tree.test.ts`
- `web/src/components`: `Marked.tsx`, `Others.tsx`, `Remove.tsx` (all new)
- `web/src/screens`: `AddGame.tsx`, `Analyses.tsx`, `Review.tsx`

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v46-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
state() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select (select count(*) || '/' || coalesce(md5(string_agg(concat_ws('|', id, name, version, doc::text), ';' order by id)), '') from chess.analyses), (select count(*) from chess.attempts), (select count(*) from chess.reviews where status = 'done')"; }
state                                     # write it down
docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select count(*) from chess.games where my_color is null"   # 0: all games there are his
```

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v45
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
sudo grep -ac 'Search the reviewed games' /usr/local/bin/chess-review     # 1 or more: the new list is in it
state                                     # as in step 2; only different if he used the app or played since
```

## Undo

If he has pasted games of others by then, version 4.5 shows them in Games. They
are not lost, and the new version puts them back in their list.

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v45 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v46/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: reviews of games between others, in the Analysis tab`, push `main`, and
`rm -r ~/chess-review-v46`.
