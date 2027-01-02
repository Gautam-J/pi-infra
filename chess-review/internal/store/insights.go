package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Gautam-J/chess-review/internal/insights"
	"github.com/Gautam-J/chess-review/internal/review"
)

// InsightsVersion changes when a game or a review does, so that figures can
// be kept until then.
func (s *Store) InsightsVersion(ctx context.Context) (string, error) {
	var v string
	err := s.pool.QueryRow(ctx, `select (select count(*) || '/' || count(*) filter (where source = 'pgn') || '/' || coalesce(max(id), 0) from chess.games) || '/' ||
		(select count(*) || '/' || coalesce(max(finished_at)::text, '') from chess.reviews where finished_at is not null)`).Scan(&v)
	return v, err
}

// InsightGames reads all his finished games, oldest first, with the moves of
// the ones that are reviewed.
func (s *Store) InsightGames(ctx context.Context) ([]*insights.Game, error) {
	rows, err := s.pool.Query(ctx, `select g.id, g.source, g.played_at, g.my_color, `+outcome+`, g.ended_by,
			case when g.my_color = 'white' then g.black else g.white end,
			case when g.my_color = 'white' then g.white_rating else g.black_rating end,
			case when g.my_color = 'white' then g.black_rating else g.white_rating end,
			coalesce(g.speed, ''), coalesce(g.rated, false),
			-- Chess.com gives the rating after the game, and Lichess the one before it and the change.
			case when g.my_color = 'white' then g.white_rating else g.black_rating end + case when g.source <> 'lichess' then 0
				else substring(g.pgn from case when g.my_color = 'white' then '\[WhiteRatingDiff "\+?(-?\d+)"\]' else '\[BlackRatingDiff "\+?(-?\d+)"\]' end)::int end,
			coalesce(g.time_control, ''), coalesce(split_part(g.opening, ':', 1), ''), g.ply_count,
			r.finished_at is not null, case when g.my_color = 'white' then r.white_accuracy else r.black_accuracy end::float8, coalesce(r.phases, '[]')
		from chess.games g left join chess.reviews r on r.game_id = g.id
		where g.my_color is not null and g.result <> '*' order by g.played_at, g.id`)
	if err != nil {
		return nil, err
	}
	byID := map[int64]*insights.Game{}
	games, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*insights.Game, error) {
		var g insights.Game
		var tc string
		var phases []byte
		if err := row.Scan(&g.ID, &g.Source, &g.PlayedAt, &g.Color, &g.Outcome, &g.EndedBy, &g.Opponent, &g.MyRating, &g.OppRating,
			&g.Speed, &g.Rated, &g.After, &tc, &g.Opening, &g.Plies, &g.Reviewed, &g.Accuracy, &phases); err != nil {
			return nil, err
		}
		g.BaseMS = BaseMS(tc)
		var list []review.Phase
		if err := json.Unmarshal(phases, &list); err != nil {
			return nil, err
		}
		side := 0
		if g.Color == "black" {
			side = 1
		}
		for _, p := range list {
			g.Phases = append(g.Phases, insights.Phase{Name: p.Name, From: p.FromPly, To: p.ToPly, Accuracy: p.Accuracy[side]})
		}
		byID[g.ID] = &g
		return &g, nil
	})
	if err != nil {
		return nil, err
	}
	rows, err = s.pool.Query(ctx, `select m.game_id, m.ply, m.color, m.san, m.label, m.loss::float8, m.white_win::float8, m.spent_ms, m.clock_ms
		from chess.moves m order by m.game_id, m.ply`)
	if err != nil {
		return nil, err
	}
	var id int64
	var color string
	var win float64
	var m insights.Move
	_, err = pgx.ForEachRow(rows, []any{&id, &m.Ply, &color, &m.SAN, &m.Label, &m.Loss, &win, &m.SpentMS, &m.ClockMS}, func() error {
		g := byID[id]
		if g == nil {
			return nil
		}
		m.Mine = color == g.Color
		m.Win = win
		if g.Color == "black" {
			m.Win = 100 - win
		}
		g.Moves = append(g.Moves, m)
		m = insights.Move{}
		return nil
	})
	return games, err
}

// BaseMS reads the first number of a time control such as 600+5, or 0.
func BaseMS(timeControl string) int64 {
	var base int64
	if strings.Contains(timeControl, "/") {
		return 0
	}
	fmt.Sscanf(timeControl, "%d", &base)
	return base * 1000
}
