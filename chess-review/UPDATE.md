# Update to version 3.5: no move twice in the engine's top moves

For the session on the Pi that installed version 3.4 (source at
`Gautam-J/chess-review` 2a52a9f). It has two parts: a new binary that reads the
engine correctly, and one run that corrects the 481 stored lists in which a
move stands twice. Gautam agreed to both on Dec 31.
**Stop at the first check that fails**, undo, and write down where you stopped.

What it changes on the Pi: the binary `/usr/local/bin/chess-review`, two
restarts of `chess-review.service`, the source in `~/chess-review`, and in the
schema `chess` only this:

- `moves`: `choices`, `second_uci` and `second_loss` of the rows with a repeat,
  and `label` and `comment` where the corrected gap to the second move makes a
  best move great or a great one best
- `mistakes.drill` of these rows, and `reviews.counts` of games with a new label

The best move, every evaluation, every accuracy, all games, studies and practice
stay. No migration. Do not queue or repeat a review.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v35                  # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v35
cd ~/chess-review-v35/chess-review
test -e READY-v3.5 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
diff -rq . ~/chess-review -x .git -x release -x bin -x 'READY*' -x .env -x node_modules -x dist
```

It must say `ready` and `OK`. The last command must name only `README.md`,
`UPDATE.md`, `cmd/chess-review/main.go`, two files in `internal/engine`,
`internal/review/analyse.go`, `internal/store/store.go` and the new
`internal/repair`. If it names more, stop, and say what.

## 2. Back up

No review may run: `queued` and `running` must not show in the first line. Wait
until they are gone.

```bash
docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select status, count(*) from chess.reviews group by 1"
systemctl is-active backup.service        # not "activating": wait until a backup is over
f=~/backups/before-chess-v35-$(date +%F-%H%M).dump
( umask 077; docker exec supabase-db pg_dump -U supabase_admin -d postgres -n chess -Fc > "$f" )
docker exec -i supabase-db pg_restore -l < "$f" | grep -c 'TABLE DATA chess'   # 14 or more
release/fix-choices/before.sh ~/backups/chess-choices
```

The last one must say `lists with a repeat: 481`, or a few more if he played
since. The two backups are his data: leave them in `~/backups`.

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v34
sudo install -m 0755 release/chess-review-linux-arm64 /usr/local/bin/chess-review
sudo systemctl restart chess-review
sleep 20
systemctl is-active chess-review                                          # active
journalctl -u chess-review --since -1min --no-pager                       # "listening", no ERROR
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/           # 403
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/    # 302, to the login
```

## 4. Correct the lists

It runs as a unit of its own with the limits of the service, and waits while
the Pi is hot. The app stays up meanwhile. Expect 20 to 45
minutes.

```bash
sudo systemd-run --unit=chess-fix-choices -p DynamicUser=yes \
  -p EnvironmentFile=/home/gautam/chess-review/deploy/.env \
  -p "UnsetEnvironment=CHESS_DB_PASSWORD CHESS_MIGRATE_DATABASE_URL" -p Environment=GOMEMLIMIT=120MiB \
  -p CPUQuota=300% -p CPUWeight=20 -p Nice=10 -p MemoryHigh=400M -p MemoryMax=500M \
  -p NoNewPrivileges=true -p PrivateTmp=true -p ProtectSystem=strict -p ProtectHome=tmpfs \
  /usr/local/bin/chess-review fix-choices --live
journalctl -u chess-fix-choices -n 20 --no-pager     # a line after each ten games
systemctl is-active chess-fix-choices                # "inactive" when it is over
```

The last line of the journal says `corrected 481 moves in 134 games` (or a few
more), with `0 moves kept their label unchecked` and `0 skipped`. If it stopped
on the way, run it again: each game is stored on its own, and it goes on with
the ones that are left. Any kept or skipped moves: say how many.

## 5. Check

```bash
release/fix-choices/check.sh ~/backups/chess-choices
sudo systemctl restart chess-review       # so that the Insights page counts the new labels
sleep 20; systemctl is-active chess-review
```

Each line with "must be 0" says 0, and `lists changed` is the number of step 2.
A rehearsal on a copy of his games corrected 126 lists with no label changed and
one new position to practise, so expect few of both. Report the numbers. If more
than 20 labels changed, say so first, and leave the undo to the chat.

## Undo

The lists alone, or the binary alone, or both, in this order:

```bash
release/fix-choices/undo.sh ~/backups/chess-choices
sudo install -m 0755 /usr/local/bin/chess-review.v34 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

`undo.sh` puts back only what the correction changed. The dump of step 2 is for
the case that something else goes wrong.

## 6. The source

```bash
cd ~/chess-review && git status --short   # must be empty; else commit that on its own first
tar -C ~/chess-review-v35/chess-review --exclude=./release --exclude='./READY*' -cf - . | tar -xf -
git status --short                        # the files of step 1, and no .env, web/dist or release
```

Commit as `fix: no repeated move in the list of top moves`, push `main`. Keep
`~/chess-review-v35` until the chat says that all is well: `undo.sh` is in it.
