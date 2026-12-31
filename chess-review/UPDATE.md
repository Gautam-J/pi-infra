# Update to version 3.3: a review page that stays still

For the session on the Pi that installed version 3.2 (source at
`Gautam-J/chess-review` 4fc7e13). The only change is the layout of the review
page on a wide screen: the moves stand at the top right and never change place,
the engine's card stands below them, and the graph below the board. The page on
a phone is the same as before. The files in `deploy/` are those of 4fc7e13.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi, and nothing else: the binary
`/usr/local/bin/chess-review`, one restart of `chess-review.service`, and the
source in `~/chess-review`. No migration. The database, `deploy/.env`,
Stockfish, the unit file, Cloudflare and every other service stay as they are.
Do not queue or repeat a review; one that runs at the restart starts again.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v33                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v33
cd ~/chess-review-v33/chess-review
test -e READY-v3.3 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only `UPDATE.md`,
`web/src/screens/Review.tsx`, `web/src/styles.css` and the new `web/src/wide.ts`.
If it names more, something changed on the Pi since 4fc7e13: stop, and say what.

## 2. Install

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v32
sudo install -m 0755 release/chess-review-linux-arm64 /usr/local/bin/chess-review
sudo systemctl restart chess-review
sleep 20
```

## 3. Check

```bash
systemctl is-active chess-review                                          # active
journalctl -u chess-review --since -1min --no-pager                       # "listening", no ERROR
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/           # 403
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/    # 302, to the login
sudo grep -ac 'game-review' /usr/local/bin/chess-review                   # 1 or more: the new layout is in it
docker exec supabase-db psql -U supabase_admin -d postgres -Atc \
  "select status, count(*) from chess.reviews group by 1"                 # none failed
```

## Undo

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v32 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 4. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v33/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: moves list that stays still on a wide screen`, push `main`, and `rm -r ~/chess-review-v33`.

## 5. In his browser

Nothing to do but to load the page again.
