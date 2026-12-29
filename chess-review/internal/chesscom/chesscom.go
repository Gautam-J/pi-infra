// Package chesscom gets games from the public data API of Chess.com. It needs
// no account. The API allows requests one after the other without a limit,
// and answers 429 to parallel ones, so this client makes one at a time.
package chesscom

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Client talks to the public API of Chess.com.
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// New returns a client of api.chess.com.
func New() *Client {
	return &Client{BaseURL: "https://api.chess.com", HTTP: &http.Client{Timeout: 2 * time.Minute}}
}

func (c *Client) get(ctx context.Context, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", lichess.UserAgent)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("chess.com: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusTooManyRequests:
		return fmt.Errorf("chess.com: %w", lichess.ErrBusy)
	default:
		return fmt.Errorf("chess.com: status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(into); err != nil {
		return fmt.Errorf("chess.com: %w", err)
	}
	return nil
}

type side struct {
	Username string `json:"username"`
	Rating   *int   `json:"rating"`
	Result   string `json:"result"`
}

type game struct {
	URL         string `json:"url"`
	UUID        string `json:"uuid"`
	PGN         string `json:"pgn"`
	TimeControl string `json:"time_control"`
	TimeClass   string `json:"time_class"`
	Rules       string `json:"rules"`
	Rated       bool   `json:"rated"`
	EndTime     int64  `json:"end_time"`
	White       side   `json:"white"`
	Black       side   `json:"black"`
	Accuracies  *struct {
		White *float64 `json:"white"`
		Black *float64 `json:"black"`
	} `json:"accuracies"`
}

// endedBy reads the result of the side that did not win.
func endedBy(g game) string {
	r := g.White.Result
	if r == "win" {
		r = g.Black.Result
	}
	switch r {
	case "checkmated":
		return "mate"
	case "resigned":
		return "resign"
	case "timeout":
		return "time"
	case "abandoned", "stalemate":
		return r
	case "agreed", "repetition", "insufficient", "50move", "timevsinsufficient":
		return "draw"
	}
	return "other"
}

// playedAt is the start of the game from the tags of the PGN, or else its end.
func playedAt(g game) time.Time {
	tag := func(name string) string {
		_, rest, ok := strings.Cut(g.PGN, "["+name+` "`)
		if !ok {
			return ""
		}
		v, _, _ := strings.Cut(rest, `"`)
		return v
	}
	if t, err := time.Parse("2006.01.02 15:04:05", tag("UTCDate")+" "+tag("UTCTime")); err == nil {
		return t
	}
	return time.Unix(g.EndTime, 0)
}

// Games calls add with each game of a user from the month of the cursor
// ("2026/02") on, and returns the next cursor: the newest month.
func (c *Client) Games(ctx context.Context, user, cursor string, add func(store.NewGameInput) error) (next string, err error) {
	base := "/pub/player/" + url.PathEscape(strings.ToLower(user)) + "/games/"
	var list struct{ Archives []string }
	if err := c.get(ctx, base+"archives", &list); err != nil {
		return "", err
	}
	next = cursor
	for _, address := range list.Archives {
		// Only the month is taken from the answer, never the address.
		parts := strings.Split(address, "/")
		if len(parts) < 2 {
			continue
		}
		month := parts[len(parts)-2] + "/" + parts[len(parts)-1]
		if _, err := time.Parse("2006/01", month); err != nil {
			return "", fmt.Errorf("chess.com: %q is not a month", month)
		}
		if month < cursor {
			continue
		}
		var archive struct{ Games []game }
		if err := c.get(ctx, base+month, &archive); err != nil {
			return "", err
		}
		for _, g := range archive.Games {
			if g.Rules != "chess" || g.PGN == "" || g.UUID == "" {
				continue
			}
			in := store.NewGameInput{
				Source: "chesscom", SourceID: g.UUID, URL: g.URL, PGN: g.PGN, Speed: g.TimeClass, Rated: &g.Rated,
				TimeControl: g.TimeControl, PlayedAt: playedAt(g), White: g.White.Username, Black: g.Black.Username,
				WhiteRating: g.White.Rating, BlackRating: g.Black.Rating, EndedBy: endedBy(g),
			}
			if a := g.Accuracies; a != nil {
				in.SiteAccuracy = [2]*float64{a.White, a.Black}
			}
			if err := add(in); err != nil {
				return "", err
			}
		}
		next = month
	}
	return next, nil
}
