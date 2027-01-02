// Package store keeps the games, reviews and practice in Postgres.
package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/openings"
	"github.com/Gautam-J/chess-review/internal/review"
)

// ErrNotFound is the error for a row that does not exist.
var ErrNotFound = errors.New("not found")

// BadGameError says why a PGN cannot be read.
type BadGameError struct{ err error }

func (e *BadGameError) Error() string { return e.err.Error() }
func (e *BadGameError) Unwrap() error { return e.err }

// Priorities of the review queue. A game between others waits for all of his,
// also when he asks for it.
const (
	Others      = -10
	OthersAsked = -5

	Backlog = 0
	NewGame = 5
	Asked   = 10
)

// Store reads and writes the schema chess.
type Store struct {
	pool *pgxpool.Pool
	// me holds the user name of Gautam on each site, in lower case.
	me map[string]string
}

// New returns a store. users maps a source (lichess, chesscom) to his name
// there.
func New(pool *pgxpool.Pool, users map[string]string) *Store {
	me := map[string]string{}
	for source, name := range users {
		if name != "" {
			me[source] = strings.ToLower(name)
		}
	}
	return &Store{pool: pool, me: me}
}

// NewGameInput is a game as a source gives it.
type NewGameInput struct {
	Source, SourceID, URL string
	PGN                   string
	Variant, Speed        string
	Rated                 *bool
	TimeControl           string
	PlayedAt              time.Time
	White, Black          string
	WhiteRating           *int
	BlackRating           *int
	EndedBy               string
	SiteAccuracy          [2]*float64
}

func (s *Store) colorOf(source, white, black string) *string {
	mine := func(name string) bool {
		if source != "pgn" {
			return s.me[source] != "" && strings.EqualFold(name, s.me[source])
		}
		for _, me := range s.me {
			if strings.EqualFold(name, me) {
				return true
			}
		}
		return false
	}
	w, b := "white", "black"
	switch {
	case mine(white):
		return &w
	case mine(black):
		return &b
	}
	return nil
}

// Plays reports whether he is one of the players.
func (s *Store) Plays(in NewGameInput) bool { return s.colorOf(in.Source, in.White, in.Black) != nil }

// AddGame stores a game and puts it in the review queue, one between others
// behind all of his. For a game that is here already it returns its id and
// added=false. A game of a site that he pasted before counts as added: it takes
// the place of the pasted one and keeps its review.
func (s *Store) AddGame(ctx context.Context, in NewGameInput, priority int) (id int64, added bool, err error) {
	g, parseErr := chess.ParsePGN(in.PGN)
	if parseErr != nil && !errors.Is(parseErr, chess.ErrNoMoves) {
		return 0, false, &BadGameError{parseErr}
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s\n", g.Start.FEN(), strings.ToLower(in.White), strings.ToLower(in.Black))
	for _, m := range g.Moves {
		fmt.Fprintln(h, m.Move.UCI())
	}
	hash := hex.EncodeToString(h.Sum(nil))
	if in.Source == "pgn" {
		in.SourceID = hash
		if id, err := s.hasPasted(ctx, in.PGN, hash); id != 0 || err != nil {
			return id, false, err
		}
	}
	opening, _ := openings.OfGame(g)
	result := g.Result
	switch result {
	case "1-0", "0-1", "1/2-1/2":
	default:
		result = "*"
	}
	if in.Variant == "" {
		in.Variant = "standard"
	}
	if in.EndedBy == "" {
		in.EndedBy = "other"
	}
	color := s.colorOf(in.Source, in.White, in.Black)
	if color == nil {
		priority = Others
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if in.Source != "pgn" {
			err := tx.QueryRow(ctx, `select id from chess.games where source = $1 and source_id = $2`, in.Source, in.SourceID).Scan(&id)
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			twin, old, err := pastedTwin(ctx, tx, in, hash)
			if err != nil {
				return err
			}
			if twin != 0 {
				id, added = twin, true
				return s.becomeSites(ctx, tx, twin, old, in)
			}
		}
		err := tx.QueryRow(ctx, `
			insert into chess.games (source, source_id, url, pgn, moves_hash, variant, speed, rated, time_control, played_at,
				white, black, white_rating, black_rating, result, ended_by, my_color, eco, opening, ply_count,
				site_white_accuracy, site_black_accuracy)
			values ($1, $2, nullif($3, ''), $4, $5, $6, nullif($7, ''), $8, nullif($9, ''), $10,
				$11, $12, $13, $14, $15, $16, $17, nullif($18, ''), nullif($19, ''), $20, $21, $22)
			on conflict (source, source_id) do nothing
			returning id`,
			in.Source, in.SourceID, in.URL, g.Text, hash, in.Variant, in.Speed, in.Rated, in.TimeControl, in.PlayedAt,
			in.White, in.Black, in.WhiteRating, in.BlackRating, result, in.EndedBy, color,
			opening.ECO, opening.Name, len(g.Moves), in.SiteAccuracy[0], in.SiteAccuracy[1]).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return tx.QueryRow(ctx, `select id from chess.games where source = $1 and source_id = $2`, in.Source, in.SourceID).Scan(&id)
		}
		if err != nil {
			return err
		}
		added = true
		if len(g.Moves) == 0 {
			return nil // nothing to review
		}
		_, err = tx.Exec(ctx, `insert into chess.reviews (game_id, priority) values ($1, $2)`, id, priority)
		return err
	})
	return id, added, err
}

// Summary is a game in the list.
type Summary struct {
	ID            int64     `json:"id"`
	Source        string    `json:"source"`
	URL           *string   `json:"url"`
	Speed         *string   `json:"speed"`
	Rated         *bool     `json:"rated"`
	TimeControl   *string   `json:"timeControl"`
	PlayedAt      time.Time `json:"playedAt"`
	White         string    `json:"white"`
	Black         string    `json:"black"`
	WhiteRating   *int      `json:"whiteRating"`
	BlackRating   *int      `json:"blackRating"`
	Result        string    `json:"result"`
	EndedBy       string    `json:"endedBy"`
	MyColor       *string   `json:"myColor"`
	ECO           *string   `json:"eco"`
	Opening       *string   `json:"opening"`
	PlyCount      int       `json:"plyCount"`
	Status        string    `json:"status"` // none, queued, running, done, failed
	Progress      int       `json:"progress"`
	Error         *string   `json:"error,omitempty"`
	WhiteAccuracy *float64  `json:"whiteAccuracy"`
	BlackAccuracy *float64  `json:"blackAccuracy"`
	// Counts holds the number of moves of each label for white and black.
	Counts json.RawMessage `json:"counts"`
}

const summaryColumns = `g.id, g.source, g.url, g.speed, g.rated, g.time_control, g.played_at, g.white, g.black,
	g.white_rating, g.black_rating, g.result, g.ended_by, g.my_color, g.eco, g.opening, g.ply_count,
	coalesce(r.status, 'none'), coalesce(r.progress, 0), r.error, r.white_accuracy::float8, r.black_accuracy::float8,
	coalesce(r.counts, '{}')`

func scanSummary(row pgx.Row, more ...any) (g Summary, err error) {
	err = row.Scan(append([]any{&g.ID, &g.Source, &g.URL, &g.Speed, &g.Rated, &g.TimeControl, &g.PlayedAt, &g.White, &g.Black,
		&g.WhiteRating, &g.BlackRating, &g.Result, &g.EndedBy, &g.MyColor, &g.ECO, &g.Opening, &g.PlyCount,
		&g.Status, &g.Progress, &g.Error, &g.WhiteAccuracy, &g.BlackAccuracy, &g.Counts}, more...)...)
	return g, err
}

// Filter narrows the list of his games. An empty field does not narrow it.
type Filter struct {
	Source  string // lichess, chesscom, pgn
	Outcome string // win, loss, draw
	Query   string // a player or an opening
	Offset  int
	Limit   int
}

// Games returns his games, newest first, and how many fit the filter.
func (s *Store) Games(ctx context.Context, f Filter) (games []Summary, total int, err error) {
	const where = ` from chess.games g left join chess.reviews r on r.game_id = g.id
		where g.my_color is not null and ($1 = '' or g.source = $1)
		and ($2 = '' or $2 = case
			when g.result = '1/2-1/2' then 'draw'
			when g.result = '*' then 'none'
			when (g.result = '1-0') = (g.my_color = 'white') then 'win' else 'loss' end)
		and ($3 = '' or strpos(lower(g.white || ' ' || g.black || ' ' || coalesce(g.opening, '')), lower($3)) > 0)`
	if err := s.pool.QueryRow(ctx, `select count(*)`+where, f.Source, f.Outcome, f.Query).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.pool.Query(ctx, `select `+summaryColumns+where+` order by g.played_at desc, g.id desc limit $4 offset $5`,
		f.Source, f.Outcome, f.Query, f.Limit, f.Offset)
	if err != nil {
		return nil, 0, err
	}
	games, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Summary, error) { return scanSummary(r) })
	return games, total, err
}

// Other is a game between others, with the headers of its PGN.
type Other struct {
	Summary
	Tags map[string]string `json:"tags"`
}

// Others returns all games in which he is no player, the newest in the app first.
func (s *Store) Others(ctx context.Context) ([]Other, error) {
	rows, err := s.pool.Query(ctx, `select `+summaryColumns+`, g.pgn from chess.games g left join chess.reviews r on r.game_id = g.id
		where g.my_color is null order by g.id desc`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (o Other, err error) {
		var pgn string
		if o.Summary, err = scanSummary(r, &pgn); err != nil {
			return o, err
		}
		o.Tags = map[string]string{}
		tags := chess.Tags(pgn)
		for _, k := range []string{"Event", "Site", "Date", "Round", "White", "Black", "Result"} {
			if tags[k] != "" {
				o.Tags[k] = tags[k]
			}
		}
		return o, nil
	})
}

// ErrHis is the error for a delete of one of his own games.
var ErrHis = errors.New("this is one of his games")

// DeleteOther removes a game between others with its review. His own games
// stay: the insights, the coach and what he practised hang on them.
func (s *Store) DeleteOther(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `delete from chess.games where id = $1 and my_color is null`, id)
	if err != nil || tag.RowsAffected() > 0 {
		return err
	}
	var exists bool
	if err := s.pool.QueryRow(ctx, `select exists (select 1 from chess.games where id = $1)`, id).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrHis
	}
	return ErrNotFound
}

// EvalJSON is an evaluation from White's side.
type EvalJSON struct {
	CP   *int `json:"cp,omitempty"`
	Mate *int `json:"mate,omitempty"`
}

// Ply is one move of a game, with its review when there is one.
type Ply struct {
	Ply       int      `json:"ply"`
	Color     string   `json:"color"`
	SAN       string   `json:"san"`
	UCI       string   `json:"uci"`
	FEN       string   `json:"fen"` // after the move
	ClockMS   *int64   `json:"clockMs"`
	SpentMS   *int64   `json:"spentMs"`
	Eval      EvalJSON `json:"eval"`
	Win       *float64 `json:"win"` // White's chance in percent
	Label     string   `json:"label,omitempty"`
	Accuracy  *float64 `json:"accuracy"`
	Loss      float64  `json:"loss"`
	BestUCI   *string  `json:"bestUci"`
	BestSAN   *string  `json:"bestSan"`
	SecondUCI *string  `json:"secondUci"`
	// SecondLoss is what the engine's second choice gives away.
	SecondLoss *float64 `json:"secondLoss"`
	Line       []string `json:"line"`
	Reply      []string `json:"reply"`
	Comment    string   `json:"comment"`
	// Choices are the engine's best moves before this one: [{san, uci, cp | mate}].
	Choices json.RawMessage `json:"choices"`
}

// Detail is a game with its moves.
type Detail struct {
	Summary
	PGN          string          `json:"pgn"`
	StartFEN     string          `json:"startFen"`
	Phases       json.RawMessage `json:"phases"`
	TurningPly   *int            `json:"turningPly"`
	Engine       *string         `json:"engine"`
	SiteAccuracy [2]*float64     `json:"siteAccuracy"`
	Plies        []Ply           `json:"plies"`
}

// Game returns one game.
func (s *Store) Game(ctx context.Context, id int64) (*Detail, error) {
	var d Detail
	var err error
	d.Summary, err = scanSummary(s.pool.QueryRow(ctx, `select `+summaryColumns+`, g.pgn, coalesce(r.phases, '[]'), r.turning_ply, r.engine,
		g.site_white_accuracy::float8, g.site_black_accuracy::float8
		from chess.games g left join chess.reviews r on r.game_id = g.id where g.id = $1`, id),
		&d.PGN, &d.Phases, &d.TurningPly, &d.Engine, &d.SiteAccuracy[0], &d.SiteAccuracy[1])
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	g, err := chess.ParsePGN(d.PGN)
	if err != nil && !errors.Is(err, chess.ErrNoMoves) {
		return nil, err
	}
	d.StartFEN = g.Start.FEN()
	d.Plies = make([]Ply, len(g.Moves))
	spent := SpentMS(g, d.TimeControl)
	turn := g.Start.Turn()
	for i, m := range g.Moves {
		p := Ply{Ply: i + 1, Color: turn.String(), SAN: m.SAN, UCI: m.Move.UCI(), FEN: m.After.FEN(), Line: []string{}, Reply: []string{}, SpentMS: spent[i], Choices: json.RawMessage(`[]`)}
		if m.ClockMS >= 0 {
			p.ClockMS = &g.Moves[i].ClockMS
		}
		d.Plies[i] = p
		turn = turn.Other()
	}
	// The moves of a finished review stay while a new one runs.
	rows, err := s.pool.Query(ctx, `select ply, eval_cp, eval_mate, white_win::float8, label, accuracy::float8, loss::float8,
		best_uci, best_san, second_uci, second_loss::float8, line, reply, comment, choices from chess.moves where game_id = $1`, id)
	if err != nil {
		return nil, err
	}
	var n int
	var p Ply
	_, err = pgx.ForEachRow(rows, []any{&n, &p.Eval.CP, &p.Eval.Mate, &p.Win, &p.Label, &p.Accuracy, &p.Loss,
		&p.BestUCI, &p.BestSAN, &p.SecondUCI, &p.SecondLoss, &p.Line, &p.Reply, &p.Comment, &p.Choices}, func() error {
		if n < 1 || n > len(d.Plies) {
			return nil
		}
		q := &d.Plies[n-1]
		q.Eval, q.Win, q.Label, q.Accuracy, q.Loss = p.Eval, p.Win, p.Label, p.Accuracy, p.Loss
		q.BestUCI, q.BestSAN, q.SecondUCI, q.SecondLoss = p.BestUCI, p.BestSAN, p.SecondUCI, p.SecondLoss
		q.Line, q.Reply, q.Comment, q.Choices = p.Line, p.Reply, p.Comment, p.Choices
		p = Ply{}
		return nil
	})
	return &d, err
}

// SpentMS returns the time that each move took, from the clock marks and the
// time control "600+5". It is nil where it cannot be known.
func SpentMS(g *chess.Game, timeControl *string) []*int64 {
	out := make([]*int64, len(g.Moves))
	if timeControl == nil {
		return out
	}
	var base, inc int64
	if n, _ := fmt.Sscanf(*timeControl, "%d+%d", &base, &inc); n == 0 || strings.Contains(*timeControl, "/") {
		return out
	}
	left := [2]int64{base * 1000, base * 1000}
	turn := g.Start.Turn()
	for i, m := range g.Moves {
		if m.ClockMS < 0 {
			return out
		}
		// Neither site gives the increment for the first move of a side, and
		// a wait before the game starts can make the value negative.
		add := inc * 1000
		if i < 2 {
			add = 0
		}
		v := max(0, left[turn]+add-m.ClockMS)
		out[i] = &v
		left[turn] = m.ClockMS
		turn = turn.Other()
	}
	return out
}

// Ask puts a game in the review queue again, before the others of its kind.
func (s *Store) Ask(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `
		insert into chess.reviews (game_id, priority) select id, case when my_color is null then $3::int else $2::int end from chess.games where id = $1 and ply_count > 0
		on conflict (game_id) do update set status = 'queued', priority = greatest(chess.reviews.priority, excluded.priority),
			progress = 0, error = null, attempts = 0, requested_at = now()
		where chess.reviews.status <> 'running'`, id, Asked, OthersAsked)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var exists bool
		if err := s.pool.QueryRow(ctx, `select exists (select 1 from chess.reviews where game_id = $1)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
	}
	return nil
}

// Job is a review to make.
type Job struct {
	GameID      int64
	Priority    int
	PGN         string
	TimeControl *string
	MyColor     *string
}

// maxAttempts is how often a review that fails is tried.
const maxAttempts = 3

// Next takes the next review of the queue, or returns nil.
func (s *Store) Next(ctx context.Context) (*Job, error) {
	var j Job
	err := s.pool.QueryRow(ctx, `
		with next as (
			select r.game_id from chess.reviews r join chess.games g on g.id = r.game_id
			where r.status = 'queued' order by r.priority desc, g.played_at desc, g.id desc limit 1
			for update of r skip locked)
		update chess.reviews r set status = 'running', progress = 0, started_at = now(), attempts = attempts + 1, error = null
		from next, chess.games g where r.game_id = next.game_id and g.id = r.game_id
		returning r.game_id, r.priority, g.pgn, g.time_control, g.my_color`).Scan(&j.GameID, &j.Priority, &j.PGN, &j.TimeControl, &j.MyColor)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &j, err
}

// MoreUrgent reports whether a review with a higher priority waits. It gives
// ErrNotFound when he deleted the game of the running one.
func (s *Store) MoreUrgent(ctx context.Context, j *Job) (yes bool, err error) {
	var here bool
	err = s.pool.QueryRow(ctx, `select exists (select 1 from chess.reviews where status = 'queued' and priority > $1),
		exists (select 1 from chess.games where id = $2)`, j.Priority, j.GameID).Scan(&yes, &here)
	if err == nil && !here {
		return false, ErrNotFound
	}
	return yes, err
}

// Progress stores how far a review is.
func (s *Store) Progress(ctx context.Context, id int64, percent int) error {
	_, err := s.pool.Exec(ctx, `update chess.reviews set progress = $2 where game_id = $1 and status = 'running'`, id, percent)
	return err
}

// Requeue puts a running review back without counting the attempt.
func (s *Store) Requeue(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `update chess.reviews set status = 'queued', progress = 0, attempts = greatest(0, attempts - 1)
		where game_id = $1 and status = 'running'`, id)
	return err
}

// RequeueAll puts back every review that a stop of the service cut off. The
// attempt counts: a game that takes the service down must not do it for ever.
func (s *Store) RequeueAll(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `update chess.reviews set progress = 0,
		status = case when attempts >= $1 then 'failed' else 'queued' end,
		error = case when attempts >= $1 then 'the review was cut off several times' end
		where status = 'running'`, maxAttempts)
	return err
}

// Failed stores an error; the review is tried again until maxAttempts.
func (s *Store) Failed(ctx context.Context, id int64, message string) error {
	_, err := s.pool.Exec(ctx, `update chess.reviews set error = $2, progress = 0,
		status = case when attempts >= $3 then 'failed' else 'queued' end, priority = least(priority, 0)
		where game_id = $1 and status = 'running'`, id, message, maxAttempts)
	return err
}

// Mistake is a move of Gautam that gave something away.
type Mistake struct {
	Ply   int
	Label string
	Theme string
	Side  string
	Phase string
	Loss  float64
	Drill bool
}

// SaveReview stores a finished review in place of an older one. What he
// practised already stays for a mistake that is still one. It gives ErrNotFound
// when the game is gone.
func (s *Store) SaveReview(ctx context.Context, id int64, g *chess.Game, timeControl *string, res review.Result, engine string, b review.Budget, mistakes []Mistake) error {
	phases, err := json.Marshal(res.Phases)
	if err != nil {
		return err
	}
	counts, err := json.Marshal(map[string]any{"white": res.Counts[0], "black": res.Counts[1]})
	if err != nil {
		return err
	}
	var turning *int
	if res.Turning > 0 {
		turning = &res.Turning
	}
	null := func(t string) *string {
		if t == "" {
			return nil
		}
		return &t
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// He may have deleted it while the review ran. From here on it stays.
		// Or its site gave it meanwhile, and now it has the clock times.
		var text string
		if err := tx.QueryRow(ctx, `select pgn, time_control from chess.games where id = $1 for share`, id).Scan(&text, &timeControl); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if now, err := chess.ParsePGN(text); err == nil && len(now.Moves) == len(g.Moves) {
			g = now
		}
		spent := SpentMS(g, timeControl)
		if _, err := tx.Exec(ctx, `delete from chess.moves where game_id = $1`, id); err != nil {
			return err
		}
		rows := make([][]any, len(res.Moves))
		before := g.Start
		for i, m := range res.Moves {
			gm := g.Moves[i]
			var clock *int64
			if gm.ClockMS >= 0 {
				clock = &g.Moves[i].ClockMS
			}
			var cp, mate *int
			switch {
			case m.Eval.Over && m.Eval.White == 0:
				cp = new(int)
			case m.Eval.Over:
				mate = new(int) // 0: the game ended in mate
			case m.Eval.IsMate:
				mate = &res.Moves[i].Eval.Mate
			default:
				cp = &res.Moves[i].Eval.CP
			}
			best := ""
			if m.BestSAN != "" {
				best = m.Best.UCI()
			}
			var secondLoss *float64
			if m.SecondUCI != "" {
				secondLoss = &res.Moves[i].SecondLoss
			}
			rows[i] = []any{id, i + 1, before.Turn().String(), gm.SAN, gm.Move.UCI(), before.FEN(), clock, spent[i], cp, mate,
				m.Eval.Win(), string(m.Label), m.Accuracy, m.Loss, null(best), null(m.BestSAN), null(m.SecondUCI), secondLoss,
				notNil(m.Line), notNil(m.Reply), m.Comment, choicesJSON(m.Choices)}
			before = gm.After
		}
		_, err := tx.CopyFrom(ctx, pgx.Identifier{"chess", "moves"}, []string{"game_id", "ply", "color", "san", "uci", "fen_before", "clock_ms", "spent_ms",
			"eval_cp", "eval_mate", "white_win", "label", "accuracy", "loss", "best_uci", "best_san", "second_uci", "second_loss", "line", "reply", "comment", "choices"},
			pgx.CopyFromRows(rows))
		if err != nil {
			return err
		}
		plies := make([]int, len(mistakes))
		for i, m := range mistakes {
			plies[i] = m.Ply
			_, err := tx.Exec(ctx, `insert into chess.mistakes (game_id, ply, label, theme, side, phase, loss, drill)
				values ($1, $2, $3, $4, $5, $6, $7, $8)
				on conflict (game_id, ply) do update set label = excluded.label, theme = excluded.theme, side = excluded.side,
					phase = excluded.phase, loss = excluded.loss, drill = excluded.drill`,
				id, m.Ply, m.Label, m.Theme, m.Side, m.Phase, m.Loss, m.Drill)
			if err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `delete from chess.mistakes where game_id = $1 and not ply = any($2)`, id, plies); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `update chess.reviews set status = 'done', progress = 100, error = null, engine = $2, nodes = $3, deep_nodes = $4,
			white_accuracy = $5, black_accuracy = $6, phases = $7, counts = $8, turning_ply = $9, finished_at = now(), priority = least(priority, 0)
			where game_id = $1`, id, engine, b.Nodes, b.DeepNodes, res.Accuracy[0], res.Accuracy[1], phases, counts, turning)
		return err
	})
}

// RepeatedChoices returns the reviewed games in which a list of the engine's
// top moves holds a move twice.
func (s *Store) RepeatedChoices(ctx context.Context) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `select distinct m.game_id from chess.moves m join chess.reviews r using (game_id)
		where r.status = 'done' and jsonb_array_length(m.choices) > (select count(distinct c->>'uci') from jsonb_array_elements(m.choices) c)
		order by 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[int64])
}

// ChoicesFix is a corrected list of the engine's top moves, with what depends
// on it. Old is the list that it replaces. Drill is nil when it stays.
type ChoicesFix struct {
	Ply        int
	Old        json.RawMessage
	Choices    []review.Choice
	SecondUCI  string
	SecondLoss float64
	Label      string
	Comment    string
	Drill      *bool
}

// FixChoices stores the corrections of one game, all or none: ok is false
// when the game has a new review meanwhile. With counts, it counts the labels
// of the game again. What he practised stays.
func (s *Store) FixChoices(ctx context.Context, id int64, fixes []ChoicesFix, counts bool) (ok bool, err error) {
	errChanged := errors.New("changed")
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var done bool
		if err := tx.QueryRow(ctx, `select status = 'done' from chess.reviews where game_id = $1 for update`, id).Scan(&done); err != nil {
			return err
		}
		if !done {
			return errChanged
		}
		for _, f := range fixes {
			var second *string
			var loss *float64
			if f.SecondUCI != "" {
				second, loss = &f.SecondUCI, &f.SecondLoss
			}
			tag, err := tx.Exec(ctx, `update chess.moves set choices = $4, second_uci = $5, second_loss = $6, label = $7, comment = $8
				where game_id = $1 and ply = $2 and choices = $3::jsonb`, id, f.Ply, string(f.Old), choicesJSON(f.Choices), second, loss, f.Label, f.Comment)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 1 {
				return errChanged
			}
			if f.Drill != nil {
				if _, err := tx.Exec(ctx, `update chess.mistakes set drill = $3 where game_id = $1 and ply = $2`, id, f.Ply, *f.Drill); err != nil {
					return err
				}
			}
		}
		if !counts {
			return nil
		}
		_, err := tx.Exec(ctx, `update chess.reviews set counts = (
				select jsonb_build_object('white', coalesce(jsonb_object_agg(label, n) filter (where color = 'white'), '{}'),
					'black', coalesce(jsonb_object_agg(label, n) filter (where color = 'black'), '{}'))
				from (select color, label, count(*) n from chess.moves where game_id = $1 group by 1, 2) l)
			where game_id = $1`, id)
		return err
	})
	if errors.Is(err, errChanged) {
		return false, nil
	}
	return err == nil, err
}

// choicesJSON is the engine's choices in the form of the column choices.
func choicesJSON(cs []review.Choice) string {
	out := make([]map[string]any, 0, len(cs))
	for _, c := range cs {
		v := map[string]any{"san": c.SAN, "uci": c.UCI}
		if c.Eval.IsMate {
			v["mate"] = c.Eval.Mate
		} else {
			v["cp"] = c.Eval.CP
		}
		out = append(out, v)
	}
	b, _ := json.Marshal(out) // maps of strings and ints always marshal
	return string(b)
}

func notNil(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// Sync is the state of the import from one site.
type Sync struct {
	Source    string     `json:"source"`
	Cursor    string     `json:"-"`
	LastRunAt *time.Time `json:"lastRunAt"`
	LastOKAt  *time.Time `json:"lastOkAt"`
	LastError *string    `json:"lastError"`
	Games     int        `json:"games"`
}

// SyncState returns the state of one source.
func (s *Store) SyncState(ctx context.Context, source string) (st Sync, err error) {
	st.Source = source
	err = s.pool.QueryRow(ctx, `select cursor, last_run_at, last_ok_at, last_error from chess.sync_state where source = $1`, source).
		Scan(&st.Cursor, &st.LastRunAt, &st.LastOKAt, &st.LastError)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil
	}
	return st, err
}

// SyncDone stores the end of an import. An empty cursor keeps the old one.
func (s *Store) SyncDone(ctx context.Context, source, cursor string, imported int, failure error) error {
	var message *string
	if failure != nil {
		m := failure.Error()
		message = &m
	}
	_, err := s.pool.Exec(ctx, `insert into chess.sync_state as s (source, cursor, last_run_at, last_ok_at, last_error, imported)
		values ($1, $2, now(), case when $3::text is null then now() end, $3, $4)
		on conflict (source) do update set cursor = coalesce(nullif(excluded.cursor, ''), s.cursor), last_run_at = now(),
			last_ok_at = coalesce(excluded.last_ok_at, s.last_ok_at), last_error = excluded.last_error, imported = s.imported + excluded.imported`,
		source, cursor, message, imported)
	return err
}

// Looking is what the import does at this moment. Chess.com can be late with a
// new game, so after he asked, it looks again for a while.
type Looking struct {
	// Checking: he asked, and the answer is not here yet.
	Checking bool `json:"checking"`
	// Until is the end of the search for a late game.
	Until *time.Time `json:"until"`
	// GaveUp: it looked until the end, and no game came.
	GaveUp bool `json:"gaveUp"`
}

// Status is the state of the service. It counts his games only.
type Status struct {
	Total   int     `json:"total"`
	Done    int     `json:"done"`
	Queued  int     `json:"queued"`
	Failed  int     `json:"failed"`
	Running *int64  `json:"running"`
	Percent int     `json:"percent"`
	Sync    []Sync  `json:"sync"`
	Looking Looking `json:"looking"` // the worker knows it
}

// Status counts the reviews and reads the state of each configured source.
func (s *Store) Status(ctx context.Context) (st Status, err error) {
	err = s.pool.QueryRow(ctx, `select (select count(*) from chess.games where my_color is not null), count(*) filter (where status = 'done'),
		count(*) filter (where status = 'queued'), count(*) filter (where status = 'failed'),
		max(game_id) filter (where status = 'running'), coalesce(max(progress) filter (where status = 'running'), 0)
		from chess.reviews r join chess.games g on g.id = r.game_id where g.my_color is not null`).Scan(&st.Total, &st.Done, &st.Queued, &st.Failed, &st.Running, &st.Percent)
	if err != nil {
		return st, err
	}
	st.Sync = []Sync{}
	for _, source := range []string{"lichess", "chesscom"} {
		if s.me[source] == "" {
			continue
		}
		one, err := s.SyncState(ctx, source)
		if err != nil {
			return st, err
		}
		if err := s.pool.QueryRow(ctx, `select count(*) from chess.games where source = $1`, source).Scan(&one.Games); err != nil {
			return st, err
		}
		st.Sync = append(st.Sync, one)
	}
	return st, nil
}

// Ping checks the connection.
func (s *Store) Ping(ctx context.Context) error { return s.pool.Ping(ctx) }
