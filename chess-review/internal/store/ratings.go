package store

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"github.com/Gautam-J/chess-review/internal/insights"
)

// SaveRatings keeps his ratings on a site as it gave them just now.
func (s *Store) SaveRatings(ctx context.Context, source string, ratings []insights.Rating) error {
	if ratings == nil {
		ratings = []insights.Rating{}
	}
	list, err := json.Marshal(ratings)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `insert into chess.sync_state (source, ratings, ratings_at) values ($1, $2, now())
		on conflict (source) do update set ratings = excluded.ratings, ratings_at = excluded.ratings_at`, source, list)
	return err
}

// Ratings returns the last ratings that each site gave.
func (s *Store) Ratings(ctx context.Context) ([]insights.Rating, error) {
	rows, err := s.pool.Query(ctx, `select source, ratings, ratings_at from chess.sync_state where ratings_at is not null`)
	if err != nil {
		return nil, err
	}
	all := []insights.Rating{}
	_, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x struct{}, err error) {
		var source string
		var text []byte
		var list []insights.Rating
		var one insights.Rating
		if err := r.Scan(&source, &text, &one.AsOf); err != nil {
			return x, err
		}
		if err := json.Unmarshal(text, &list); err != nil {
			return x, err
		}
		for _, v := range list {
			v.Source, v.AsOf = source, one.AsOf
			all = append(all, v)
		}
		return x, nil
	})
	return all, err
}
