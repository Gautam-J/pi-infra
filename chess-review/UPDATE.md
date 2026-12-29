# Update to version 2

For the session on the Pi that installed version 1. Version 2 adds sounds, the
Insights page and a deeper look at each game. **Stop at the first check that
fails**, undo, and write down where you stopped.

What it changes on the Pi, and nothing else: the binary
`/usr/local/bin/chess-review`, one restart of `chess-review.service`, and the
source in `~/chess-review`.

- **No migration.** The database, the role and `deploy/.env` stay as they are.
- **No review is lost, and none has to run again.** The new figures come from
  the stored reviews. A game under review at the restart starts again.
- The unit file, Cloudflare, the tunnel, the boot settings and every other
  service stay as they are.
- Undo needs only the old binary: version 1 reads the same tables.

Never print a secret. Do not switch the branch of `~/pi-infra`.

## 1. Get this version

```bash
git -C ~/pi-infra fetch origin claude/chess-review-app-k12rtx
mkdir ~/chess-review-v2                   # must not exist yet
git -C ~/pi-infra archive FETCH_HEAD chess-review | tar -x -C ~/chess-review-v2
cd ~/chess-review-v2/chess-review
test -e READY-v2 && echo ready
(cd release && sha256sum -c SHA256SUMS && gunzip -k chess-review-linux-arm64.gz)
```

It must say `ready` and `OK`. Else stop.

## 2. Look first

```bash
systemctl is-active chess-review          # active
systemctl is-active backup.service        # not "activating": wait until a backup is over
docker exec supabase-db psql -U supabase_admin -d postgres -Atc \
  "select status, count(*) from chess.reviews group by 1"
```

Write the number of `done` down.

## 3. Install

```bash
sudo cp -a /usr/local/bin/chess-review /usr/local/bin/chess-review.v1
sudo install -m 0755 release/chess-review-linux-arm64 /usr/local/bin/chess-review
sudo systemctl restart chess-review
sleep 20
```

## 4. Check

```bash
systemctl is-active chess-review                                                                  # active
journalctl -u chess-review --since -2min --no-pager                                               # "listening", no ERROR
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/                                   # 403
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8700/api/insights                       # 403
curl -s -o /dev/null -w '%{http_code}\n' https://chess.neoquant.trade/                            # 302, to the login
sudo grep -ac 'What the numbers say' /usr/local/bin/chess-review                                  # 1 or more: the new pages are in it
systemctl is-active lifeos-admin cloudflared docker                                               # active, three times
```

Run the query of step 2 again after about ten minutes: `done` is not lower than
before and goes on growing while games are `queued`, and none is `failed`.

## Undo

```bash
sudo install -m 0755 /usr/local/bin/chess-review.v1 /usr/local/bin/chess-review
sudo systemctl restart chess-review
```

Then run the checks of step 4 again, without the one for `What the numbers say`.

## 5. The source

`~/chess-review` is the repository `Gautam-J/chess-review`. Bring its files up
to this version, and keep `deploy/.env`, which is not in git:

```bash
cd ~/chess-review && git status --short   # look: is there anything of your own that is not committed?
tar -C ~/chess-review-v2/chess-review --exclude=./release --exclude=./READY --exclude=./READY-v2 -cf - . | tar -xf -
git status --short
```

If the first `git status` lists changes, commit them on their own first, and
look at `git diff` afterwards, so that none is lost. The second one must list
no `.env`, `web/dist` or `release`. Commit as
`feat: sounds, insights and a deeper look at each game`, and push `main`.

## 6. At the end

- `rm -r ~/chess-review-v2`. Leave `/usr/local/bin/chess-review.v1` there: it
  is the way back.
- Report: installed or undone, the number of reviewed games before and after,
  and anything skipped.
