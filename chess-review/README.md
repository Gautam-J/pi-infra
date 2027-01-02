# chess-review

Reviews Gautam's chess games in the way of chess.com, on his Raspberry Pi,
and coaches him on what goes wrong again and again.

- **Import.** Every 30 minutes it asks the public APIs of Lichess and
  Chess.com for new games. A PGN can be pasted too. All games are in Postgres,
  schema `chess`.
- **Review.** Stockfish looks at each position twice as deep where it matters.
  The app gives accuracy, a label for each move, the move that decided the
  game, accuracy by phase, and a sentence of explanation. Below that it tells
  the story of the game, with the biggest swings, the time of each move and
  more figures of both sides. For an inaccuracy, a mistake, a miss or a blunder
  the card has the better moves, and a tap shows each one on the board.
- **Insights.** What all games say together: findings in plain words, results
  by color, opponent and hour, won positions that slipped away, mistakes by
  phase, piece and thinking time, and openings. At the top stand his ratings of
  today on both sites.
- **Coach.** It names the motif behind each mistake, shows which ones cost the
  most, and mixes his own positions with Lichess puzzles about the same
  motifs. Own positions come back after 1, 3, 7, 21, 60 and 180 days.
- **Repertoire.** It reads his public Lichess studies, where he writes his
  lines. It lists the replies that they have no answer to, the most common
  first; drills the lines from memory; and shows in each game who left them,
  and where.
- **Analysis.** A board for any game or puzzle: he pastes a PGN or a FEN,
  starts from the first position, or sets one up. It shows the three best lines
  and a live score, takes variations, comments, move marks and arrows, and
  keeps what he saves. The seven headers of the PGN (players, event, site, date,
  round, result) stand above the moves, and he can change them. A search finds a
  saved one by its title or any of those headers.
- **Picture.** In the Analysis tab he picks, pastes or drops a screenshot or a
  photo of a printed puzzle, and gets the position on a board beside it. Squares
  that were hard to read are marked. He says who moves, fixes what is wrong, and
  analyses it. The picture stays in his browser.
- **Games of others.** In the Analysis tab he pastes the game of anyone, and it
  gets the same review as his own. These games have a list of their own, with a
  search and a delete. They wait behind his in the queue, and count nowhere else.
- **Share.** Every page with a board has the same button. It copies the FEN of
  the position on the board and the PGN around it, and sends the PGN as a file
  from the phone or saves it on the Mac. A puzzle that is not solved yet gives
  only the FEN, since the PGN has the answer in it. Nothing gets a link.
- **Sounds.** Each kind of move has its own, with a switch to mute them.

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

## How the insights count

`internal/insights` works them out from the stored reviews at each request, so
no game needs a new review and there is no table for them. The games stay in
memory until a new game or review comes.

- The main measure is **big mistakes in 100 moves**: a mistake, a miss or a
  blunder. Book moves, forced moves and positions with less than a 10% chance
  do not count, since little can go wrong in them.
- A **won position** is one with a chance of 80% or more after his own move, a
  lost one 20% or less.
- A **finding** needs a minimum of games or moves, and a difference that is
  unlikely to be chance (a test of two shares, z of 1.96 or more). At most four
  weak points and one strong point show, each with what it rests on.
- Less than a minute on the clock is time trouble, in games of three minutes
  or more. Games within 90 minutes of each other are one sitting.

His ratings come from the sites with each import: `chess_rapid.last` of
Chess.com's stats, and the `perfs` of a Lichess user that have rated games. The
last answer is kept in `chess.sync_state`, and no answer never stops an import.
A rated game that is newer than the answer wins, since Chess.com hands out old
copies. The rating lines have one line for each site and speed, count rated
games only, and show the rating after each game: for Lichess that is the rating
before it plus the change in its PGN.

## How the repertoire works

He writes on Lichess only; the app never changes a study. `internal/repertoire`
joins the chapters of a color into one book by position, so an order of moves
does not matter.

| Part | Rule |
|---|---|
| The color of a study | His choice in the app, else the word White or Black in the name of the study or the chapter, else the side of the board. |
| His answers | His moves in the study, except the ones that it marks `?`, `??` or `?!`. The first one is the main move, the others count as right too. A bad move of the opponent is a move to answer. |
| Left out | Chapters from a set position, whole games, and studies that he turned off. The page says why. |
| How common a reply is | The share in a sample of Lichess games near his rating, which counts as 30 games, together with his own games in the position. The shares along a line are multiplied. |
| The idea of the engine | The cloud evaluation of Lichess, stored in `chess.position_ideas`. The Pi searches nothing for it. |
| Drills | A move that he knows comes back after 3, 7, 21, 60 and 180 days, a missed one tomorrow and once more in the same drill. When the study gets a different move, it is new. |

The sample is `internal/popular/moves.tsv.gz`, made by `cmd/popular-moves` from
a monthly file of [database.lichess.org](https://database.lichess.org) (CC0). The
opening explorer of Lichess would need a token of his account.

Studies are fetched with the games every 30 minutes, and at once with the button
on the page. A study that is not public any more is hidden, with its progress
kept.

## How games come in

Every 30 minutes, and on "Check for new". Lichess gives what is newer than the
last game. Chess.com has a list of months that can be days behind: on Jan 2,
2027 it had no January yet, though the month itself had his game. So the app
also asks for this month and the one before, and only the list moves the cursor.

Chess.com hands out stored copies. Its documentation says that they are renewed
at most every 12 hours; on Jan 2, 2027 the copy of the month was minutes old, in
one place older than in another. Nothing that the app sends makes it newer. So
when "Check for new" brings nothing, the worker asks for this month again by
itself, each minute first, then every two and every five, for an hour
(`internal/worker/worker.go`). One request at a time, and when the site asks for
time it gets 10 minutes or more. The log says how old each copy was:
`journalctl -u chess-review | grep "chess.com answered"`.

A game that he pastes before its site gives it stays one game
(`internal/store/join.go`). The import finds the pasted one by its players and
moves, and by its time where both have one, and gives it the details of the site.
Its id, review, practice and notes stay. Pairs from before that are joined when
the service starts.

## How the analysis board works

The engine is a small Stockfish 19 in WebAssembly that runs in his browser
(`web/src/engine`), so the Pi does nothing for it. Its network is much smaller
than the one of the reviews, so a score can differ a little from a review. It
thinks for 12 seconds on a position, or 90 on his word, and stops when the page
is in the background. `web/src/engine.ts` shows only whole reports, by the rule
of `internal/engine`.

An analysis is a tree of moves in `chess.analyses`, as `analysis.Doc`. The
server reads a pasted text, and plays every move before it stores one. Changes
that are not saved yet stay in the browser (`web/src/drafts.ts`). A save on a
second device over a newer one asks first. The policy of the page allows
WebAssembly (`wasm-unsafe-eval`), and nothing else is new in it.

## How a picture is read

All of it runs in his browser, in a worker that loads only then
(`web/src/picture`). `find.ts` looks for boards: dark shapes with four corners,
or else the points where four squares meet, as a grid that may be tilted.
`read.ts` takes the 64 squares from above and asks two small models of fenshot,
one for the boards of the sites and one for books. Below 70% a square is marked.
Of 676 boards on made pictures, screenshots came out fully right in 99 of 100,
single book diagrams in 97, photos of them in 97, and boards on a page with
several in 91. The colour at the bottom is a guess from the pawns and kings.
Castling is a guess from where kings and rooks stand, and en passant is left out.

## How the coach picks

A set has ten things: up to four of his own positions, first the ones that are
due and then the most costly, and Lichess puzzles on his three costliest themes.

- **Recent games first.** A mistake of 15 games ago counts half as much as one
  of the last game, for his own positions and for the themes. The themes come
  from his last 60 games.
- **Level.** Lichess has five, around 900, 1200, 1500, 1800 and 2100. A theme
  starts at the one closest to the mean of his last five rated Lichess games.
  Eight solved of the last ten go one up, seven missed one down. Within a level
  the puzzles closest to his rating come first. Chess.com has a lower scale, so
  its rating does not count here.
- **Credit.** A try counts for the theme that the puzzle came for. The tries
  before version 4.1 count for the theme that it was fetched for.

## Sounds

`web/src/sound.ts` makes them with Web Audio from noise and tones. There are no
sound files. A browser allows sound only after the first tap, and an iPhone is
silent when its ring switch is off.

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
- `chess-review fix-choices` counts the reviews of a version before 3.5 whose
  list of top moves holds a move twice; with `--live` it corrects the lists.
- For work on the web app: `go test -tags e2e ./internal/e2e -run TestServe
  -timeout 0` serves the API on port 8701 with a stand-in for Access (it needs
  `CHESS_E2E_DATABASE_URL`), and `npm --prefix web run dev` the pages.

Settings are in `deploy/.env.example`.

## Sources and licences

The board is [chessground](https://github.com/lichess-org/chessground) of
Lichess, GPL-3.0. That is fine for a private app; publishing this app would
put it under the GPL too. The opening names are of
[chess-openings](https://github.com/lichess-org/chess-openings), CC0. The
engine in the browser is [Stockfish.js](https://github.com/nmrugg/stockfish.js),
GPL-3.0.
The two models that read pictures are of [fenshot](https://github.com/scoriiu/fenshot),
MIT (`web/src/picture/LICENSE-fenshot.txt`).
Puzzles come from the Lichess API, 30 at a time, when practice needs them. The
counts of common replies are from the Lichess database, CC0.
