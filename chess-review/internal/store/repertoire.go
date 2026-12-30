package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// Study is one of his Lichess studies.
type Study struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
	PGN       string
	Choice    *string // white, black, off
	FetchedAt time.Time
}

// Studies returns the studies that are public now, the oldest first.
func (s *Store) Studies(ctx context.Context) ([]Study, error) {
	rows, err := s.pool.Query(ctx, `select id, name, created_at, updated_at, pgn, choice, fetched_at from chess.studies
		where gone_at is null order by created_at, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Study])
}

// SaveStudy stores a study, or its new version. His choice stays.
func (s *Store) SaveStudy(ctx context.Context, x Study) error {
	_, err := s.pool.Exec(ctx, `insert into chess.studies (id, name, created_at, updated_at, pgn) values ($1, $2, $3, $4, $5)
		on conflict (id) do update set name = excluded.name, created_at = excluded.created_at, updated_at = excluded.updated_at,
			pgn = excluded.pgn, fetched_at = now(), gone_at = null`, x.ID, x.Name, x.CreatedAt, x.UpdatedAt, x.PGN)
	return err
}

// KeepStudies hides every study that is not in the list.
func (s *Store) KeepStudies(ctx context.Context, ids []string) error {
	_, err := s.pool.Exec(ctx, `update chess.studies set gone_at = now() where gone_at is null and id <> all($1::text[])`, ids)
	return err
}

// ChooseStudy sets the color of a study; nil leaves it to the names.
func (s *Store) ChooseStudy(ctx context.Context, id string, choice *string) error {
	tag, err := s.pool.Exec(ctx, `update chess.studies set choice = $2 where id = $1 and gone_at is null`, id, choice)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// StudySync is the state of the study import.
type StudySync struct {
	LastRunAt *time.Time `json:"lastRunAt"`
	LastOKAt  *time.Time `json:"lastOkAt"`
	LastError *string    `json:"lastError"`
}

// StudySync reads the state of the study import.
func (s *Store) StudySync(ctx context.Context) (st StudySync, err error) {
	err = s.pool.QueryRow(ctx, `select last_run_at, last_ok_at, last_error from chess.study_sync`).Scan(&st.LastRunAt, &st.LastOKAt, &st.LastError)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return st, err
}

// StudySyncDone stores how an import ended.
func (s *Store) StudySyncDone(ctx context.Context, failure error) error {
	var message *string
	if failure != nil {
		t := failure.Error()
		message = &t
	}
	_, err := s.pool.Exec(ctx, `insert into chess.study_sync (last_run_at, last_ok_at, last_error)
		values (now(), case when $1::text is null then now() end, $1)
		on conflict (only_row) do update set last_run_at = now(), last_error = $1,
			last_ok_at = coalesce(excluded.last_ok_at, chess.study_sync.last_ok_at)`, message)
	return err
}

// LineCard is how well he knows his move in a position.
type LineCard struct {
	Position string
	Move     string
	Stage    int
	DueOn    time.Time
}

// LineCards returns the cards of a color by position.
func (s *Store) LineCards(ctx context.Context, side string) (map[string]LineCard, error) {
	rows, err := s.pool.Query(ctx, `select position, move, stage, due_on from chess.line_cards where side = $1`, side)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LineCard])
	out := make(map[string]LineCard, len(list))
	for _, c := range list {
		out[c.Position] = c
	}
	return out, err
}

// SaveLineTry stores a try and the card after it.
func (s *Store) SaveLineTry(ctx context.Context, side string, c LineCard, solved bool) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into chess.line_cards (side, position, move, stage, due_on) values ($1, $2, $3, $4, $5::date)
			on conflict (side, position) do update set move = excluded.move, stage = excluded.stage, due_on = excluded.due_on`,
			side, c.Position, c.Move, c.Stage, c.DueOn.Format(time.DateOnly)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into chess.line_attempts (side, position, move, solved) values ($1, $2, $3, $4)`, side, c.Position, c.Move, solved)
		return err
	})
}

// LineTries counts the tries since a time.
func (s *Store) LineTries(ctx context.Context, since time.Time) (tried, solved int, err error) {
	err = s.pool.QueryRow(ctx, `select count(*), count(*) filter (where solved) from chess.line_attempts where at >= $1`, since).Scan(&tried, &solved)
	return tried, solved, err
}

// PositionIdeas is what the engine says about a position.
type PositionIdeas struct {
	Ideas     json.RawMessage
	FetchedAt time.Time
}

// Ideas returns the stored ideas by position.
func (s *Store) Ideas(ctx context.Context, positions []string) (map[string]PositionIdeas, error) {
	rows, err := s.pool.Query(ctx, `select position, ideas, fetched_at from chess.position_ideas where position = any($1::text[])`, positions)
	if err != nil {
		return nil, err
	}
	out := map[string]PositionIdeas{}
	var key string
	var x PositionIdeas
	_, err = pgx.ForEachRow(rows, []any{&key, &x.Ideas, &x.FetchedAt}, func() error {
		out[key] = x
		x = PositionIdeas{}
		return nil
	})
	return out, err
}

// SaveIdeas stores the ideas for a position; an empty list says that there
// are none yet.
func (s *Store) SaveIdeas(ctx context.Context, position string, ideas json.RawMessage, depth int) error {
	_, err := s.pool.Exec(ctx, `insert into chess.position_ideas (position, ideas, depth) values ($1, $2, nullif($3, 0))
		on conflict (position) do update set ideas = excluded.ideas, depth = excluded.depth, fetched_at = now()`, position, ideas, depth)
	return err
}

// OwnGame is a game of his with its moves in PGN.
type OwnGame struct {
	ID       int64
	Color    string
	Outcome  string
	PlayedAt time.Time
	PGN      string
}

// OwnGamesVersion changes when a game comes.
func (s *Store) OwnGamesVersion(ctx context.Context) (v string, err error) {
	err = s.pool.QueryRow(ctx, `select count(*) || '/' || coalesce(max(id), 0) from chess.games where my_color is not null`).Scan(&v)
	return v, err
}

// OwnGames returns all his games, oldest first.
func (s *Store) OwnGames(ctx context.Context) ([]OwnGame, error) {
	rows, err := s.pool.Query(ctx, `select id, my_color, `+outcome+`, played_at, pgn from chess.games where my_color is not null order by played_at, id`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OwnGame])
}
