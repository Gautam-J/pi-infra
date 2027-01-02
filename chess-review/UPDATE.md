# Update to version 4.8: late games, and no doubles of pasted games

For the session on the Pi that installed version 4.7 (source at
`Gautam-J/chess-review` 74634d3). On Jan 2 Gautam wrote that "check for new"
does not fetch a game that he just finished, and asked whether a PGN that he
pastes comes in twice when Chess.com gives it. His word: "Fix both".
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, one restart
of `chess-review.service`, and the source in `~/chess-review`. **No migration.**
At its start the service joins each pasted game with the same game of Chess.com
or Lichess, if both are there. Only his game 2936 (pasted on Jan 2) can have such
a double now. The row that stays keeps its review and practice. Do not queue or
repeat a review; one that runs at the restart starts again. Do not paste a game
or press "Check for new" to test it: he does that.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v48                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v48
cd ~/chess-review-v48/chess-review
test -e READY-v4.8 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only these, and if it
names more, stop, and say what:

- `README.md`, `UPDATE.md`
- `internal/chesscom`: `chesscom.go`
- `internal/store`: `join.go` (new), `join_test.go` (new), `store.go`
- `internal/web`: `web.go`, `web_test.go`
- `internal/worker`: `worker.go`, `worker_test.go`, `late_test.go` (new)
- `web/src`: `api.ts`, `styles.css`, `screens/Games.tsx`

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v48-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
q() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "$1"; }
state() { q "select (select count(*) || '/' || coalesce(md5(string_agg(concat_ws('|', id, name, version, doc::text), ';' order by id)), '') from chess.analyses), (select count(*) from chess.attempts), (select count(*) from chess.games), (select count(*) from chess.reviews where status = 'done')"; }
double() { q "select g.id, g.source, r.status, r.finished_at from chess.games g left join chess.reviews r on r.game_id = g.id where moves_hash in (select moves_hash from chess.games where source = 'pgn' or id = 2936) order by 1"; }
state; double                             # write both down
```

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v47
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
sudo grep -ac 'The app keeps looking until' /usr/local/bin/chess-review  # 1 or more: the new text is in it
state; double
```

Without a double in step 2, `state` is the same, unless he used the app or
played since. With one, the log says `joined pasted games with the same ones of a
site games=1`, the games and the done reviews are one less each (the reviews only
if both were done), and `double` shows one row with source `chesscom`, whose
review is done. The analyses and the attempts never change.

## Undo

Nothing that is stored depends on this version. A game that was joined stays
joined and is fine in version 4.7 too; the dump of step 2 is there if it is not.

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v47 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v48/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `fix: look longer for late games, and join a pasted game with its site's copy`,
push `main`, and `rm -r ~/chess-review-v48`.
