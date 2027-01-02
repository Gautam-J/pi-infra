package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrChanged says that somebody saved a newer version.
var ErrChanged = errors.New("store: a newer version is there")

// AnalysisRow is a saved analysis in the list.
type AnalysisRow struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	FEN     string `json:"fen"`
	Flipped bool   `json:"flipped"`
	// Tags has the headers that he can change, and no others.
	Tags      map[string]string `json:"tags"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

// Analyses returns all saved analyses, the newest first.
func (s *Store) Analyses(ctx context.Context) ([]AnalysisRow, error) {
	rows, err := s.pool.Query(ctx, `select id, name, fen, coalesce((doc->>'flipped')::boolean, false), 
			(select jsonb_object_agg(key, value) from jsonb_each(doc->'tags')
				where key in ('Event', 'Site', 'Date', 'Round', 'White', 'Black', 'Result')), updated_at
		from chess.analyses order by updated_at desc, id desc`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AnalysisRow])
}

// Analysis is one saved analysis.
type Analysis struct {
	ID        int64           `json:"id"`
	Name      string          `json:"name"`
	Doc       json.RawMessage `json:"doc"`
	Version   int             `json:"version"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// Analysis returns a saved analysis.
func (s *Store) Analysis(ctx context.Context, id int64) (*Analysis, error) {
	var a Analysis
	err := s.pool.QueryRow(ctx, `select id, name, doc, version, updated_at from chess.analyses where id = $1`, id).
		Scan(&a.ID, &a.Name, &a.Doc, &a.Version, &a.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &a, err
}

// AddAnalysis stores a new analysis.
func (s *Store) AddAnalysis(ctx context.Context, name string, doc json.RawMessage, fen string) (id int64, err error) {
	err = s.pool.QueryRow(ctx, `insert into chess.analyses (name, doc, fen) values ($1, $2, $3) returning id`, name, doc, fen).Scan(&id)
	return id, err
}

// SaveAnalysis stores the next version of an analysis. It returns ErrChanged
// when version is not the newest one; 0 overwrites any.
func (s *Store) SaveAnalysis(ctx context.Context, id int64, name string, doc json.RawMessage, fen string, version int) (next int, err error) {
	err = s.pool.QueryRow(ctx, `update chess.analyses set name = $2, doc = $3, fen = $4, version = version + 1, updated_at = now()
		where id = $1 and $5 in (0, version) returning version`, id, name, doc, fen, version).Scan(&next)
	if !errors.Is(err, pgx.ErrNoRows) {
		return next, err
	}
	if _, err := s.Analysis(ctx, id); err != nil {
		return 0, err
	}
	return 0, ErrChanged
}

// DeleteAnalysis removes an analysis for good.
func (s *Store) DeleteAnalysis(ctx context.Context, id int64) error {
	tag, err := s.pool.Exec(ctx, `delete from chess.analyses where id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
