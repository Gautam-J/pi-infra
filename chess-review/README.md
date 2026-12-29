# chess-review

Reviews Gautam's chess games in the way of chess.com, on his Raspberry Pi,
and coaches him on what goes wrong again and again.

- **Import.** Every 30 minutes it asks the public APIs of Lichess and
  Chess.com for new games. A PGN can be pasted too. All games are in Postgres,
  schema `chess`.
- **Review.** Stockfish looks at each position twice as deep where it matters.
  The app gives accuracy, a label for each move, the move that decided the
  game, accuracy by phase, and a sentence of explanation.
- **Coach.** It names the motif behind each mistake, shows which ones cost the
  most, and mixes his own positions with Lichess puzzles about the same
  motifs. Own positions come back after 1, 3, 7, 21, 60 and 180 days.

One Go binary serves a JSON API and a React app on `127.0.0.1:8700`, behind
Cloudflare Access. [DEPLOY.md](DEPLOY.md) puts it on the Pi.

## How a review works

| Part | Rule |
|---|---|
| Win chance, move accuracy, game accuracy | The formulas of Lichess ([lichess.org/page/accuracy](https://lichess.org/page/accuracy)). A test compares them with the accuracy that Lichess gave three of his games. |
| Phases | The rules of Lichess. A test compares them with eight games. |
| Inaccuracy, mistake, blunder | A move that gives away 5, 10 or 15 points of the win chance, as on Lichess. |
| Book | The position is on the way to a named opening of the Lichess list, and costs less than 10 points. |
| Best, excellent, good | The first choice of the engine; less than 2 points lost; less than 5. |
| Great | The first choice, when every other move loses 10 points or more. Not for taking back or taking a free piece. |
| Brilliant | A sound sacrifice: a piece can be taken at a loss, safe moves were there, and the position stays good. |
| Miss | The opponent just went wrong, and the move lets it go. Also a mate in 5 or less that was not played. |
| The move that decided it | The first big mistake of the loser after which the winner was never worse again. |

The rules are in `internal/review`, the motifs in `internal/coach`. To try them
on a PGN file without a database: `go run ./cmd/review-pgn game.pgn`.

## Being gentle on the Pi

One review at a time, one engine thread, and a low priority for CPU and disk.
A review waits while the Pi is over 68 degrees or has less than 400 MB of
memory available. The engine leaves memory after two idle minutes. A game that
is asked for in the app goes before the backlog.

## Commands

- `make test` runs all tests. It needs `CHESS_TEST_DATABASE_URL`, a server for
  throwaway databases, and Stockfish for the tests that use it.
- `make build` builds the web app and then `bin/chess-review`; `make arm64`
  builds the binary for the Pi on any machine.
- `chess-review engine` prints how fast the engine is here.
- For work on the web app: `go test -tags e2e ./internal/e2e -run TestServe
  -timeout 0` serves the API on port 8701 with a stand-in for Access (it needs
  `CHESS_E2E_DATABASE_URL`), and `npm --prefix web run dev` the pages.

Settings are in `deploy/.env.example`.

## Sources and licences

The board is [chessground](https://github.com/lichess-org/chessground) of
Lichess, GPL-3.0. That is fine for a private app; publishing this app would
put it under the GPL too. The opening names are of
[chess-openings](https://github.com/lichess-org/chess-openings), CC0.
Puzzles come from the Lichess API, 30 at a time, when practice needs them.
