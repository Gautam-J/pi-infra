package chess

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// GameMove is one half-move of a game.
type GameMove struct {
	Move  Move
	SAN   string
	After Position
	// ClockMS is the time left after the move, or -1 when the PGN has none.
	ClockMS int64
}

// Game is one game of a PGN file: its tags and its main line.
type Game struct {
	Tags   map[string]string
	Start  Position
	Moves  []GameMove
	Result string
	// Text is the PGN of this game alone.
	Text string
}

var (
	tagLine  = regexp.MustCompile(`^\s*\[\s*([A-Za-z0-9_]+)\s+"((?:[^"\\]|\\.)*)"\s*\]\s*$`)
	clkMark  = regexp.MustCompile(`\[%clk\s+(\d+):(\d{1,2}):(\d{1,2})(?:\.(\d+))?\]`)
	moveNum  = regexp.MustCompile(`^\d+\.*`)
	setStart = "FEN"
)

// ErrNoMoves comes with a game whose PGN has tags at most: one that ended
// before the first move, or a text that is no PGN.
var ErrNoMoves = errors.New("the PGN has no moves")

// SplitPGN cuts a text into its games. A game starts at a tag line that
// comes after moves, so a text without any tag is one game.
func SplitPGN(text string) []string {
	text = strings.TrimPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "\ufeff")
	var games []string
	var cur []string
	moves := false
	flush := func() {
		if t := strings.TrimSpace(strings.Join(cur, "\n")); t != "" {
			games = append(games, t)
		}
		cur, moves = nil, false
	}
	for _, line := range strings.Split(text, "\n") {
		if tagLine.MatchString(line) {
			if moves {
				flush()
			}
		} else if strings.TrimSpace(line) != "" {
			moves = true
		}
		cur = append(cur, line)
	}
	flush()
	return games
}

func readTag(line string) (key, value string, ok bool) {
	m := tagLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[1], strings.NewReplacer(`\"`, `"`, `\\`, `\`).Replace(m[2]), true
}

// Tags reads only the tags of a game.
func Tags(text string) map[string]string {
	tags := map[string]string{}
	for line := range strings.Lines(text) {
		if k, v, ok := readTag(line); ok {
			tags[k] = v
		} else if line = strings.TrimSpace(line); line != "" && line[0] != '%' {
			break // the moves
		}
	}
	return tags
}

// ParsePGN reads one game. It keeps the main line and the clock marks, and
// leaves out comments, variations and NAGs.
func ParsePGN(text string) (*Game, error) {
	g := &Game{Tags: map[string]string{}, Start: Start(), Result: "*", Text: strings.TrimSpace(text)}
	var body strings.Builder
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := readTag(line); ok && strings.TrimSpace(body.String()) == "" {
			g.Tags[k] = v
			continue
		}
		if strings.HasPrefix(line, "%") {
			continue
		}
		body.WriteString(line)
		body.WriteByte('\n')
	}
	switch strings.ToLower(g.Tags["Variant"]) {
	case "", "standard", "chess", "from position", "fromposition":
	default:
		return nil, fmt.Errorf("the variant %q is not standard chess", g.Tags["Variant"])
	}
	if fen := g.Tags[setStart]; fen != "" {
		p, err := ParseFEN(fen)
		if err != nil {
			return nil, err
		}
		g.Start = p
	}
	if r := g.Tags["Result"]; r != "" {
		g.Result = r
	}
	pos := g.Start
	s := body.String()
	depth := 0
	for i := 0; i < len(s); {
		switch ch := s[i]; {
		case ch == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return nil, fmt.Errorf("a comment after move %d has no end", len(g.Moves))
			}
			if m := clkMark.FindStringSubmatch(s[i : i+end]); m != nil && depth == 0 && len(g.Moves) > 0 {
				g.Moves[len(g.Moves)-1].ClockMS = clockMS(m)
			}
			i += end + 1
		case ch == ';':
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s) - i - 1
			}
			i += end + 1
		case ch == '(':
			depth++
			i++
		case ch == ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("a ) after move %d has no (", len(g.Moves))
			}
			i++
		case ch == ' ' || ch == '\n' || ch == '\t' || ch == '\r':
			i++
		default:
			end := strings.IndexAny(s[i:], " \n\t\r{}();")
			if end < 0 {
				end = len(s) - i
			}
			if end == 0 { // a lone }
				i++
				continue
			}
			tok := s[i : i+end]
			i += end
			if depth > 0 || tok[0] == '$' {
				continue
			}
			switch tok {
			case "1-0", "0-1", "1/2-1/2", "*":
				if g.Tags["Result"] == "" {
					g.Result = tok
				}
				continue
			}
			if tok[0] != '0' { // 0-0 is castling, not a move number
				tok = moveNum.ReplaceAllString(tok, "")
			}
			tok = strings.TrimLeft(tok, ".…")
			if tok == "" || strings.Trim(tok, "!?") == "" {
				continue
			}
			m, err := pos.ParseSAN(tok)
			if err != nil {
				return nil, fmt.Errorf("move %d: %w", len(g.Moves)/2+1, err)
			}
			san := pos.SAN(m)
			pos = pos.play(m)
			g.Moves = append(g.Moves, GameMove{Move: m, SAN: san, After: pos, ClockMS: -1})
		}
	}
	if len(g.Moves) == 0 {
		return g, ErrNoMoves
	}
	return g, nil
}

func clockMS(m []string) int64 {
	n := func(t string) int64 { v, _ := strconv.ParseInt(t, 10, 64); return v }
	ms := (n(m[1])*3600 + n(m[2])*60 + n(m[3])) * 1000
	if m[4] != "" {
		ms += n((m[4] + "00")[:3])
	}
	return ms
}
