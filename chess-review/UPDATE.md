# Update to version 4: the analysis board

For the session on the Pi that installed version 3.5 (source at
`Gautam-J/chess-review` 1458a95). It adds a tab Analysis: a board for any PGN,
FEN or position, with an engine in the browser, notes, and saved analyses.
Gautam said yes to the install on Jan 2.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: one new table `chess.analyses` (migration 5), the
binary `/usr/local/bin/chess-review`, one restart of `chess-review.service`, and
the source in `~/chess-review`. Games, reviews, studies, practice,
`deploy/.env`, the unit file and every other service stay as they are. Do not
queue or repeat a review; one that runs at the restart starts again.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v4                   # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v4
cd ~/chess-review-v4/chess-review
test -e READY-v4 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz && chmod +x chess-review-linux-arm64)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only these. If it names
more, stop, and say what.

- changed: `README.md`, `UPDATE.md`, `internal/chess/tree.go`,
  `internal/web/web.go`, `internal/web/web_test.go`, and in `web/src`:
  `App.tsx`, `api.ts`, `labels.tsx`, `styles.css`, `components/Board.tsx`
- new: `internal/analysis`, `internal/store/analyses.go`,
  `internal/web/analyses.go`, `migrations/00005_analyses.sql`, and in `web/src`:
  `engine`, `engine.ts`, `tree.ts`, `tree.test.ts`, `position.ts`, `drafts.ts`,
  `components/EnginePanel.tsx`, `components/MoveTree.tsx`,
  `screens/Analyses.tsx`, `screens/Analysis.tsx`, `screens/SetUp.tsx`

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v4-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 13
count() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select (select count(*) from chess.games), (select count(*) from chess.reviews where status = 'done'), (select count(*) from chess.attempts), (select count(*) from chess.line_attempts), (select count(*) from chess.studies), (select max(version_id) from chess.goose_db_version)"; }
count                                     # write it down; the last number is 4
```

## 3. Install

The running version does not mind the new table, so it comes first:

```bash
( set -a; . ~/chess-review/deploy/.env; set +a; release/chess-review-linux-arm64 migrate --live )   # applied 5
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v35
sudo install -m 0755 release/chess-review-linux-arm64 /usr/local/bin/chess-review
sudo systemctl restart chess-review
sleep 20
```

## 4. Check

```bash
systemctl is-active chess-review                                          # active
journalctl -u chess-review --since -1min --no-pager                       # "listening", no ERROR
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/           # 403
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/api/analyses   # 403
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/    # 302, to the login
sudo grep -ac 'stockfish-19-lite-single' /usr/local/bin/chess-review      # 1 or more: the engine is in it
docker exec supabase-db psql -U supabase_admin -d postgres -Atc "set role chess_review; select count(*) from chess.analyses"   # SET, then 0
count                                     # as in step 2, with 5 at the end; games and attempts can be more if he played
```

## Undo

Only the binary goes back. The table stays: version 3.5 does not see it, and it
may hold analyses that he saved.

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v35 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v4/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: analysis board`, push `main`, and `rm -r ~/chess-review-v4`.
