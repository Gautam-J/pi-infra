# Update to version 4.7: share the FEN and PGN at every board

For the session on the Pi that installed version 4.6 (source at
`Gautam-J/chess-review` a1d49a8). Gautam asked on Jan 2 to share the FEN and the
PGN "basically anywhere the chess board shows up".
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, one restart
of `chess-review.service`, and the source in `~/chess-review`. **No migration,
and no change to what is stored.** Do not queue or repeat a review; one that runs
at the restart starts again. Do not paste a game to test it: he does that.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v47                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v47
cd ~/chess-review-v47/chess-review
test -e READY-v4.7 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only these, and if it
names more, stop, and say what:

- `README.md`, `UPDATE.md`
- `web/src`: `styles.css`, `pgn.ts` (new), `pgn.test.ts` (new)
- `web/src/components`: `Share.tsx` (new)
- `web/src/screens`: `Analyses.tsx`, `Analysis.tsx`, `Coach.tsx`, `Drill.tsx`, `Practice.tsx`, `Repertoire.tsx`, `Review.tsx`, `SetUp.tsx`

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v47-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
state() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select (select count(*) || '/' || coalesce(md5(string_agg(concat_ws('|', id, name, version, doc::text), ';' order by id)), '') from chess.analyses), (select count(*) from chess.attempts), (select count(*) from chess.reviews where status = 'done')"; }
state                                     # write it down
```

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v46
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
sudo grep -ac 'Share the FEN or PGN' /usr/local/bin/chess-review         # 1 or more: the new button is in it
state                                     # as in step 2; only different if he used the app or played since
```

## Undo

Nothing that is stored depends on this version.

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v46 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v47/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: share the FEN and PGN at every board`, push `main`, and
`rm -r ~/chess-review-v47`.
