# Update to version 4.2: the details of a game in an analysis

For the session on the Pi that installed version 4.1 (source at
`Gautam-J/chess-review` 2a4beaa). Gautam asked on Jan 2 to see and change the
headers of a PGN in an analysis: event, site, date, round, white, black, result.
It also takes away the cream box behind the accuracy in the Games tab, which
version 4 brought.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, one restart
of `chess-review.service`, and the source in `~/chess-review`. **No migration,
and no change to what is stored**: the headers were saved already. Do not queue
or repeat a review; one that runs at the restart starts again.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v42                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v42
cd ~/chess-review-v42/chess-review
test -e READY-v4.2 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only `README.md`,
`UPDATE.md`, `analysis.go` and `analysis_test.go` in `internal/analysis`, and in
`web/src`: `tags.ts` and `components/GameDetails.tsx` (new), `tree.ts`,
`tree.test.ts`, `styles.css`, `components/MoveTree.tsx`, `screens/Analysis.tsx`.
If it names more, stop, and say what.

## 2. Back up

```bash
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v42-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14
state() { docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select (select count(*) || '/' || coalesce(md5(string_agg(concat_ws('|', id, name, version, doc::text), ';' order by id)), '') from chess.analyses), (select count(*) from chess.attempts), (select count(*) from chess.reviews where status = 'done')"; }
state                                     # write it down
```

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v41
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
sudo grep -ac 'Change the details' /usr/local/bin/chess-review            # 1 or more: the new form is in it
state                                     # as in step 2; only different if he used the app since
```

## Undo

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v41 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

## 5. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v42/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `feat: details of a game in an analysis, and no box behind the accuracy`, push `main`, and
`rm -r ~/chess-review-v42`.
