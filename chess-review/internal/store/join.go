package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Gautam-J/chess-review/internal/chess"
)

// A game that he pastes before its site gives it would be here twice. So an
// import that finds the pasted one makes it the game of the site: the row keeps
// its id, its review and its practice, and gets what the site knows.

// sameGame tells whether a pasted game is the one that a site gave. Both have
// the same players, start and moves already. Two short games against the same
// opponent can have that too, so their times must not speak against it.
func sameGame(pasted, site string, url string, playedAt time.Time) bool {
	p, s := chess.Tags(pasted), chess.Tags(site)
	known := func(r string) bool { return r == "1-0" || r == "0-1" || r == "1/2-1/2" }
	if a, b := p["Result"], s["Result"]; known(a) && known(b) && a != b {
		return false
	}
	// The address can prove that it is the game, not that it is another one:
	// the page of Chess.com and its API write it in two ways.
	for _, tag := range []string{"Link", "Site"} {
		if a := strings.TrimSuffix(p[tag], "/"); strings.HasPrefix(a, "https://") && url != "" && a == strings.TrimSuffix(url, "/") {
			return true
		}
	}
	if a, err := time.Parse("2006.01.02 15:04:05", p["UTCDate"]+" "+p["UTCTime"]); err == nil {
		d := a.Sub(playedAt).Abs()
		return d < 2*time.Minute
	}
	// A date without a zone can be a day off.
	if d, err := time.Parse("2006.01.02", p["Date"]); err == nil {
		y, m, day := playedAt.UTC().Date()
		if d.Sub(time.Date(y, m, day, 0, 0, 0, 0, time.UTC)).Abs() > 24*time.Hour {
			return false
		}
	}
	if a, ok := clock(p["EndTime"]); ok {
		if b, ok := clock(s["EndTime"]); ok {
			d := (a - b).Abs()
			return min(d, 24*time.Hour-d) < 2*time.Minute
		}
	}
	return true
}

// clock reads "9:28:40 GMT+0530" and "09:28:40", which is UTC.
func clock(s string) (time.Duration, bool) {
	at, zone, _ := strings.Cut(s, " ")
	t, err := time.Parse("15:04:05", at)
	if err != nil {
		return 0, false
	}
	d := time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second
	if zone != "" {
		z, err := time.Parse("GMT-0700", zone)
		if err != nil {
			return 0, false
		}
		_, off := z.Zone()
		d -= time.Duration(off) * time.Second
	}
	return (d%(24*time.Hour) + 24*time.Hour) % (24 * time.Hour), true
}

// pastedTwin returns the pasted game that is the same as one of a site, locked
// for the change, or 0.
func pastedTwin(ctx context.Context, tx pgx.Tx, in NewGameInput, hash string) (id int64, pgn string, err error) {
	err = tx.QueryRow(ctx, `select id, pgn from chess.games where source = 'pgn' and moves_hash = $1 and ply_count > 0 for update`, hash).Scan(&id, &pgn)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil || !sameGame(pgn, in.PGN, in.URL, in.PlayedAt) {
		return 0, "", err
	}
	return id, pgn, nil
}

// hasPasted returns the game that is the same as one that he pastes now, or 0.
func (s *Store) hasPasted(ctx context.Context, pgn, hash string) (int64, error) {
	rows, err := s.pool.Query(ctx, `select id, source, pgn, coalesce(url, ''), played_at from chess.games where moves_hash = $1 order by source = 'pgn', played_at desc`, hash)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id                int64
			source, text, url string
			at                time.Time
		)
		if err := rows.Scan(&id, &source, &text, &url, &at); err != nil {
			return 0, err
		}
		if source == "pgn" || sameGame(pgn, text, url, at) {
			return id, nil
		}
	}
	return 0, rows.Err()
}

// becomeSites gives a pasted game the details of its site. A review that is
// done stays: the moves are the same. Only the clock times are new to it.
func (s *Store) becomeSites(ctx context.Context, tx pgx.Tx, id int64, old string, in NewGameInput) error {
	text := in.PGN
	if hasNotes(old) {
		text = old // his own notes are in it
	}
	g, err := chess.ParsePGN(in.PGN)
	if err != nil {
		return err
	}
	color := s.colorOf(in.Source, in.White, in.Black)
	if _, err := tx.Exec(ctx, `update chess.games set source = $2, source_id = $3, url = nullif($4, ''), pgn = $5, speed = nullif($6, ''), rated = $7,
			time_control = coalesce(nullif($8, ''), time_control), played_at = $9, white_rating = coalesce($10, white_rating), black_rating = coalesce($11, black_rating),
			ended_by = coalesce(nullif($12, ''), ended_by), my_color = $13, site_white_accuracy = $14, site_black_accuracy = $15 where id = $1`,
		id, in.Source, in.SourceID, in.URL, strings.TrimSpace(text), in.Speed, in.Rated, in.TimeControl, in.PlayedAt, in.WhiteRating, in.BlackRating,
		in.EndedBy, color, in.SiteAccuracy[0], in.SiteAccuracy[1]); err != nil {
		return err
	}
	return setClocks(ctx, tx, id, g, &in.TimeControl)
}

func setClocks(ctx context.Context, tx pgx.Tx, id int64, g *chess.Game, timeControl *string) error {
	var plies []int
	var clocks, spent []*int64
	for i, v := range SpentMS(g, timeControl) {
		if g.Moves[i].ClockMS < 0 {
			continue
		}
		plies, clocks, spent = append(plies, i+1), append(clocks, &g.Moves[i].ClockMS), append(spent, v)
	}
	_, err := tx.Exec(ctx, `update chess.moves m set clock_ms = n.clock, spent_ms = n.spent
		from unnest($2::int[], $3::bigint[], $4::bigint[]) n (ply, clock, spent) where m.game_id = $1 and m.ply = n.ply`, id, plies, clocks, spent)
	return err
}

// hasNotes tells whether a PGN has comments in words or side lines.
func hasNotes(pgn string) bool {
	_, moves, ok := strings.Cut(pgn, "\n\n")
	if !ok {
		moves = pgn
	}
	for rest := moves; ; {
		_, after, ok := strings.Cut(rest, "{")
		if !ok {
			break
		}
		note, next, _ := strings.Cut(after, "}")
		for {
			a, b, ok := strings.Cut(note, "[%")
			if !ok {
				break
			}
			_, b, _ = strings.Cut(b, "]")
			note = a + b
		}
		if strings.TrimSpace(note) != "" {
			return true
		}
		rest = next
	}
	return false
}

// JoinDoubles joins the games that are here twice already, once pasted and
// once from a site, and returns how many there were. The row that stays is the
// one with more to lose: practice first, then a review, then the older one.
func (s *Store) JoinDoubles(ctx context.Context) (int, error) {
	rows, err := s.pool.Query(ctx, `select p.id, g.id from chess.games p join chess.games g on g.moves_hash = p.moves_hash and g.source <> 'pgn'
		where p.source = 'pgn' and p.ply_count > 0 order by p.id, g.played_at desc`)
	if err != nil {
		return 0, err
	}
	pairs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (p [2]int64, err error) { return p, r.Scan(&p[0], &p[1]) })
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range pairs {
		joined := false
		err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) (err error) { joined, err = s.join(ctx, tx, p[0], p[1]); return err })
		if err != nil {
			return n, fmt.Errorf("games %d and %d: %w", p[0], p[1], err)
		}
		if joined {
			n++
		}
	}
	return n, nil
}

func (s *Store) join(ctx context.Context, tx pgx.Tx, pasted, site int64) (bool, error) {
	var old string
	err := tx.QueryRow(ctx, `select pgn from chess.games where id = $1 and source = 'pgn' for update`, pasted).Scan(&old)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // joined with another one just now
	} else if err != nil {
		return false, err
	}
	in := NewGameInput{}
	err = tx.QueryRow(ctx, `select source, source_id, coalesce(url, ''), pgn, coalesce(speed, ''), rated, coalesce(time_control, ''), played_at, white, black,
		white_rating, black_rating, ended_by, site_white_accuracy::float8, site_black_accuracy::float8 from chess.games where id = $1 and source <> 'pgn' for update`, site).
		Scan(&in.Source, &in.SourceID, &in.URL, &in.PGN, &in.Speed, &in.Rated, &in.TimeControl, &in.PlayedAt, &in.White, &in.Black,
			&in.WhiteRating, &in.BlackRating, &in.EndedBy, &in.SiteAccuracy[0], &in.SiteAccuracy[1])
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if !sameGame(old, in.PGN, in.URL, in.PlayedAt) {
		return false, nil
	}
	var keep int64
	if err := tx.QueryRow(ctx, `select g.id from chess.games g left join chess.reviews r on r.game_id = g.id where g.id in ($1, $2)
		order by (select count(*) from chess.attempts a where a.game_id = g.id) desc, (r.status = 'done') desc nulls last, r.finished_at is not null desc, g.id limit 1`,
		pasted, site).Scan(&keep); err != nil {
		return false, err
	}
	drop := pasted + site - keep
	// What he practised on the other one counts too, where the mistake is the same.
	for _, q := range []string{
		`update chess.attempts a set game_id = $1 where game_id = $2 and exists (select 1 from chess.mistakes m where m.game_id = $1 and m.ply = a.ply)`,
		`update chess.mistakes k set stage = d.stage, due_on = d.due_on from chess.mistakes d where k.game_id = $1 and d.game_id = $2 and d.ply = k.ply and d.stage > k.stage`,
	} {
		if _, err := tx.Exec(ctx, q, keep, drop); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx, `delete from chess.games where id = $1`, drop); err != nil {
		return false, err
	}
	if keep == pasted {
		return true, s.becomeSites(ctx, tx, keep, old, in)
	}
	return true, nil
}
