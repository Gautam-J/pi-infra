package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Example is one place where a theme cost him something.
type Example struct {
	GameID   int64     `json:"gameId"`
	Ply      int       `json:"ply"`
	SAN      string    `json:"san"`
	BestSAN  string    `json:"bestSan"`
	Label    string    `json:"label"`
	Loss     float64   `json:"loss"`
	Opponent string    `json:"opponent"`
	PlayedAt time.Time `json:"playedAt"`
}

// Weakness sums up one theme over his newest games.
type Weakness struct {
	Theme   string `json:"theme"`
	Count   int    `json:"count"`
	Games   int    `json:"games"`
	Missed  int    `json:"missed"`
	Allowed int    `json:"allowed"`
	// Cost is the chance to win given away in all, in points.
	Cost     float64   `json:"cost"`
	Solved   int       `json:"solved"`
	Tried    int       `json:"tried"`
	Examples []Example `json:"examples"`
}

// recentGames is the CTE of his newest reviewed games; $1 is how many.
const recentGames = `recent as (
	select g.id, g.my_color, g.played_at, g.opening, g.eco, g.result, g.white, g.black, g.source,
		case when g.my_color = 'white' then r.white_accuracy else r.black_accuracy end::float8 as accuracy, r.phases
	from chess.games g join chess.reviews r on r.game_id = g.id and r.finished_at is not null
	where g.my_color is not null order by g.played_at desc, g.id desc limit $1)`

// Weaknesses returns the themes of his mistakes, the most costly first.
func (s *Store) Weaknesses(ctx context.Context, games int) ([]Weakness, error) {
	rows, err := s.pool.Query(ctx, `with `+recentGames+`,
		found as (select m.*, r.played_at, v.san, coalesce(v.best_san, '') as best_san,
			case when r.my_color = 'white' then r.black else r.white end as opponent,
			row_number() over (partition by m.theme order by m.loss desc, r.played_at desc) as n
			from chess.mistakes m join recent r on r.id = m.game_id join chess.moves v on v.game_id = m.game_id and v.ply = m.ply),
		tries as (select theme, count(*) as tried, count(*) filter (where solved) as solved from chess.attempts group by theme)
		select f.theme, count(*), count(distinct f.game_id), count(*) filter (where side = 'missed'), count(*) filter (where side = 'allowed'),
			sum(loss)::float8, coalesce(max(t.solved), 0), coalesce(max(t.tried), 0),
			json_agg(json_build_object('gameId', game_id, 'ply', ply, 'san', san, 'bestSan', best_san, 'label', label, 'loss', loss,
				'opponent', opponent, 'playedAt', played_at) order by n) filter (where n <= 5)
		from found f left join tries t on t.theme = f.theme group by f.theme order by sum(loss) desc`, games)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (w Weakness, err error) {
		err = row.Scan(&w.Theme, &w.Count, &w.Games, &w.Missed, &w.Allowed, &w.Cost, &w.Solved, &w.Tried, &w.Examples)
		return w, err
	})
}

// GamePoint is one game on the line of his accuracy.
type GamePoint struct {
	ID       int64           `json:"id"`
	PlayedAt time.Time       `json:"playedAt"`
	Accuracy *float64        `json:"accuracy"`
	Outcome  string          `json:"outcome"`
	Color    string          `json:"color"`
	Phases   json.RawMessage `json:"phases"`
}

// Trend returns his newest reviewed games, oldest first.
func (s *Store) Trend(ctx context.Context, games int) ([]GamePoint, error) {
	rows, err := s.pool.Query(ctx, `with `+recentGames+` select id, played_at, accuracy, `+outcome+`, my_color, phases from recent order by played_at, id`, games)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[GamePoint])
}

const outcome = `case when result = '1/2-1/2' then 'draw' when result = '*' then 'none'
	when (result = '1-0') = (my_color = 'white') then 'win' else 'loss' end`

// Pace compares the time he takes for good moves and for big mistakes.
type Pace struct {
	Moves        int      `json:"moves"`
	Mistakes     int      `json:"mistakes"`
	FastMistakes int      `json:"fastMistakes"`
	AvgMS        *float64 `json:"avgMs"`
	MistakeMS    *float64 `json:"mistakeMs"`
}

// FastMS is the limit under which a move counts as played fast.
const FastMS = 5000

// Pace reads the clock of his moves after the opening. A fast mistake is a
// mistake, miss or blunder within FastMS with more than two minutes left.
func (s *Store) Pace(ctx context.Context, games int) (p Pace, err error) {
	err = s.pool.QueryRow(ctx, `with `+recentGames+`
		select count(*), count(*) filter (where bad), count(*) filter (where bad and spent_ms < $2 and clock_ms > 120000),
			avg(spent_ms)::float8, (avg(spent_ms) filter (where bad))::float8
		from (select v.spent_ms, v.clock_ms, v.label in ('mistake', 'blunder', 'miss') as bad
			from chess.moves v join recent r on r.id = v.game_id and r.my_color = v.color
			where v.spent_ms is not null and v.label not in ('book', 'forced')) x`, games, FastMS).
		Scan(&p.Moves, &p.Mistakes, &p.FastMistakes, &p.AvgMS, &p.MistakeMS)
	return p, err
}

// OpeningStat sums up his games in one opening with one color.
type OpeningStat struct {
	Name     string   `json:"name"`
	Color    string   `json:"color"`
	Games    int      `json:"games"`
	Wins     int      `json:"wins"`
	Draws    int      `json:"draws"`
	Losses   int      `json:"losses"`
	Accuracy *float64 `json:"accuracy"` // of the opening phase
}

// Openings groups all his games by opening family and color. Accuracy comes
// from the games that are reviewed.
func (s *Store) Openings(ctx context.Context) ([]OpeningStat, error) {
	rows, err := s.pool.Query(ctx, `select split_part(opening, ':', 1), my_color, count(*),
			count(*) filter (where `+outcome+` = 'win'), count(*) filter (where `+outcome+` = 'draw'), count(*) filter (where `+outcome+` = 'loss'),
			avg((select (p->'accuracy'->>(case when my_color = 'white' then 0 else 1 end))::float8
				from jsonb_array_elements(r.phases) p where p->>'name' = 'opening' limit 1))
		from chess.games g left join chess.reviews r on r.game_id = g.id
		where my_color is not null and opening is not null and result <> '*'
		group by 1, 2 order by 3 desc, 1`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OpeningStat])
}

// Habit is a weak move that he played more than once in the same position.
type Habit struct {
	Color   string  `json:"color"`
	FEN     string  `json:"fen"`
	SAN     string  `json:"san"`
	UCI     string  `json:"uci"`
	BestSAN string  `json:"bestSan"`
	BestUCI string  `json:"bestUci"`
	Times   int     `json:"times"`
	Loss    float64 `json:"loss"`
	Ply     int     `json:"ply"`
	Opening string  `json:"opening"`
	GameID  int64   `json:"gameId"` // the newest game with it
}

// Habits finds the moves of his first twelve that cost something again and
// again. These are the holes in his repertoire.
func (s *Store) Habits(ctx context.Context) ([]Habit, error) {
	rows, err := s.pool.Query(ctx, `
		select v.color, (array_agg(v.fen_before order by g.played_at desc))[1], v.san, min(v.uci),
			(array_agg(v.best_san order by g.played_at desc))[1], (array_agg(v.best_uci order by g.played_at desc))[1],
			count(*), avg(v.loss)::float8, min(v.ply), coalesce((array_agg(g.opening order by g.played_at desc))[1], ''),
			(array_agg(g.id order by g.played_at desc))[1]
		from chess.moves v join chess.games g on g.id = v.game_id and g.my_color = v.color
		where v.ply <= 24 and v.best_san is not null
		group by v.color, substring(v.fen_before from '^\S+ \S+ \S+ \S+'), v.san
		having count(*) >= 2 and avg(v.loss) >= 4
		order by count(*) * avg(v.loss) desc limit 12`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Habit])
}

// Drill is one of his own positions to solve.
type Drill struct {
	GameID   int64
	Ply      int
	Theme    string
	FEN      string
	Color    string
	SAN      string
	BestUCI  string
	Line     []string
	Comment  string
	Opponent string
	PlayedAt time.Time
	Stage    int
	Last     *string // the move before, nil at the start of a game
}

// Drills returns own positions that are due, the ones to repeat first, then
// the most costly ones. An empty theme takes all.
func (s *Store) Drills(ctx context.Context, theme string, today time.Time, limit int) ([]Drill, error) {
	rows, err := s.pool.Query(ctx, `
		select m.game_id, m.ply, m.theme, v.fen_before, v.color, v.san, v.best_uci, v.line, v.comment,
			case when g.my_color = 'white' then g.black else g.white end, g.played_at, m.stage, b.uci
		from chess.mistakes m join chess.moves v on v.game_id = m.game_id and v.ply = m.ply join chess.games g on g.id = m.game_id
		left join chess.moves b on b.game_id = m.game_id and b.ply = m.ply - 1
		where m.drill and v.best_uci is not null and v.best_uci <> v.uci and ($1 = '' or m.theme = $1) and (m.due_on is null or m.due_on <= $2::date)
		order by m.due_on nulls last, m.loss * case when g.played_at > now() - interval '180 days' then 2 else 1 end desc, m.game_id, m.ply
		limit $3`, theme, today.Format(time.DateOnly), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Drill])
}

// Puzzle is a stored puzzle of Lichess.
type Puzzle struct {
	ID     string
	FEN    string
	Last   string
	Moves  []string
	Rating int
	Themes []string
	Theme  string
	Level  string
}

// AddPuzzles stores puzzles and returns how many are new.
func (s *Store) AddPuzzles(ctx context.Context, puzzles []Puzzle) (added int, err error) {
	for _, p := range puzzles {
		tag, err := s.pool.Exec(ctx, `insert into chess.puzzles (id, fen, last_uci, moves, rating, themes, theme, level) values ($1, $2, $3, $4, $5, $6, $7, $8)
			on conflict (id) do nothing`, p.ID, p.FEN, p.Last, p.Moves, p.Rating, p.Themes, p.Theme, p.Level)
		if err != nil {
			return added, err
		}
		added += int(tag.RowsAffected())
	}
	return added, nil
}

// FreshPuzzles returns puzzles of a theme and level that he has not tried,
// or that he failed more than a week ago.
func (s *Store) FreshPuzzles(ctx context.Context, theme, level string, limit int) ([]Puzzle, error) {
	rows, err := s.pool.Query(ctx, `select p.id, p.fen, p.last_uci, p.moves, p.rating, p.themes, p.theme, p.level from chess.puzzles p
		where $1 = any(p.themes) and p.level = $2 and not exists (select 1 from chess.attempts a
			where a.puzzle_id = p.id and (a.solved or a.at > now() - interval '7 days'))
		order by p.rating / 50, p.id limit $3`, theme, level, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Puzzle])
}

// PuzzleResult is one try at a puzzle, for the choice of the level.
type PuzzleResult struct {
	Level  string
	Solved bool
}

// PuzzleResults returns the tries at puzzles of a theme, oldest first.
func (s *Store) PuzzleResults(ctx context.Context, theme string) ([]PuzzleResult, error) {
	rows, err := s.pool.Query(ctx, `select p.level, a.solved from chess.attempts a join chess.puzzles p on p.id = a.puzzle_id
		where a.theme = $1 order by a.at, a.id`, theme)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[PuzzleResult])
}

// gaps is the number of days until a solved position comes back.
var gaps = []int{1, 3, 7, 21, 60, 180}

// Attempt stores one try. Exactly one of puzzle and (game, ply) is set. An
// own position moves on in its repetition: later after a hit, tomorrow after
// a miss.
func (s *Store) Attempt(ctx context.Context, puzzle string, game int64, ply int, solved bool, spentMS int64, today time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if puzzle != "" {
			tag, err := tx.Exec(ctx, `insert into chess.attempts (puzzle_id, theme, solved, spent_ms) select id, theme, $2, $3 from chess.puzzles where id = $1`,
				puzzle, solved, spentMS)
			if err == nil && tag.RowsAffected() == 0 {
				return ErrNotFound
			}
			return err
		}
		var stage int
		err := tx.QueryRow(ctx, `select stage from chess.mistakes where game_id = $1 and ply = $2 for update`, game, ply).Scan(&stage)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		days := 1
		if solved {
			days = gaps[min(stage, len(gaps)-1)]
			stage++
		} else {
			stage = 0
		}
		if _, err := tx.Exec(ctx, `update chess.mistakes set stage = $3, due_on = $4::date where game_id = $1 and ply = $2`,
			game, ply, stage, today.AddDate(0, 0, days).Format(time.DateOnly)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `insert into chess.attempts (game_id, ply, theme, solved, spent_ms) select game_id, ply, theme, $3, $4 from chess.mistakes where game_id = $1 and ply = $2`,
			game, ply, solved, spentMS)
		return err
	})
}

// PracticeStats counts his practice.
type PracticeStats struct {
	Due         int `json:"due"`
	Tried7      int `json:"tried7"`
	Solved7     int `json:"solved7"`
	TriedToday  int `json:"triedToday"`
	SolvedToday int `json:"solvedToday"`
}

// Practice counts the positions that are due and the tries of the last week.
func (s *Store) Practice(ctx context.Context, today time.Time) (p PracticeStats, err error) {
	start := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	err = s.pool.QueryRow(ctx, `select (select count(*) from chess.mistakes m join chess.moves v on v.game_id = m.game_id and v.ply = m.ply
			where m.drill and v.best_uci <> v.uci and (m.due_on is null or m.due_on <= $1::date)),
		count(*), count(*) filter (where solved), count(*) filter (where at >= $2), count(*) filter (where solved and at >= $2)
		from chess.attempts where at >= $2 - interval '6 days'`, today.Format(time.DateOnly), start).
		Scan(&p.Due, &p.Tried7, &p.Solved7, &p.TriedToday, &p.SolvedToday)
	return p, err
}
