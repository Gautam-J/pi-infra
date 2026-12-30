// Package repertoire puts his Lichess studies to work. It joins the chapters
// of a color into one book, finds the replies that the book has no answer to,
// makes drills of its lines, and finds the place where a game left them.
package repertoire

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
)

// Study is a study as Lichess gives it.
type Study struct {
	ID        string
	Name      string
	CreatedAt time.Time
	UpdatedAt time.Time
	PGN       string
	// Choice is what he set in the app: white, black, off, or empty.
	Choice string
}

// Chapter is a chapter of a study, ready to use.
type Chapter struct {
	StudyID string    `json:"-"`
	Name    string    `json:"name"`
	URL     string    `json:"url"`
	Side    string    `json:"side"` // white, black, or empty when it is left out
	Moves   int       `json:"moves"`
	Why     string    `json:"why,omitempty"` // why it is left out
	Written time.Time `json:"-"`
	tree    *chess.Tree
}

// Move is a move of the book.
type Move struct {
	UCI     string
	SAN     string
	Glyph   string
	Note    string
	Marks   []chess.Mark
	Chapter *Chapter
	to      string // the position after it
}

// Weak says that the study itself calls it a bad move.
func (m *Move) Weak() bool { return m.Glyph == "?" || m.Glyph == "??" || m.Glyph == "?!" }

// Node is a position of the book.
type Node struct {
	Pos   chess.Position
	Key   string
	Mine  bool // he is to move
	Moves []*Move
	// Chapter is the first one that comes here.
	Chapter *Chapter
}

func (n *Node) find(uci string) *Move {
	for _, m := range n.Moves {
		if m.UCI == uci {
			return m
		}
	}
	return nil
}

// Answers returns the moves that he wants to play here, the main one first.
func (n *Node) Answers() []*Move {
	if !n.Mine {
		return nil
	}
	var out []*Move
	for _, m := range n.Moves {
		if !m.Weak() {
			out = append(out, m)
		}
	}
	return out
}

// Book holds the lines of one color. Positions are joined, so an order of
// moves does not matter.
type Book struct {
	Side     string
	Chapters []*Chapter
	nodes    map[string]*Node
}

var (
	whiteWord = regexp.MustCompile(`(?i)\bwhite\b`)
	blackWord = regexp.MustCompile(`(?i)\bblack\b`)
)

func named(s string) string {
	switch w, b := whiteWord.MatchString(s), blackWord.MatchString(s); {
	case w && !b:
		return "white"
	case b && !w:
		return "black"
	}
	return ""
}

// Read reads the chapters of a study. The color comes from his choice, else
// from the name of the study or of the chapter, else from the side of the
// board: he does not always turn the board for Black.
func Read(s Study) []*Chapter {
	var out []*Chapter
	for _, text := range chess.SplitPGN(s.PGN) {
		c := &Chapter{StudyID: s.ID}
		out = append(out, c)
		t, err := chess.ParseTree(text)
		if err != nil {
			c.Name, c.Why = "A chapter", "it cannot be read: "+err.Error()
			continue
		}
		c.Name, c.URL = t.Tags["ChapterName"], t.Tags["ChapterURL"]
		if !strings.HasPrefix(c.URL, "https://lichess.org/study/") {
			c.URL = "https://lichess.org/study/" + s.ID
		}
		if c.Name == "" {
			c.Name = t.Tags["Event"]
		}
		c.Written = s.CreatedAt
		if w, err := time.Parse("2006.01.02 15:04:05", t.Tags["UTCDate"]+" "+t.Tags["UTCTime"]); err == nil {
			c.Written = w
		}
		c.Moves = count(t.Next)
		start := chess.Start()
		switch {
		case s.Choice == "off":
			c.Why = "you turned this study off"
		case t.Start.Key() != start.Key():
			c.Why = "it starts from a set position"
		case t.Tags["White"] != "" && t.Tags["White"] != "?" && s.Choice == "":
			c.Why = "it is a game, not a line"
		case c.Moves == 0:
			c.Why = "it has no moves yet"
		default:
			c.tree = t
			for _, side := range []string{s.Choice, named(s.Name), named(c.Name), t.Tags["Orientation"], "white"} {
				if side == "white" || side == "black" {
					c.Side = side
					break
				}
			}
		}
	}
	return out
}

func count(list []*chess.Branch) int {
	n := len(list)
	for _, b := range list {
		n += count(b.Next)
	}
	return n
}

// NewBook joins the chapters of a color. A bad move of his own stays as a
// warning, without the lines after it: they are no line to play.
func NewBook(side string, chapters []*Chapter) *Book {
	b := &Book{Side: side, nodes: map[string]*Node{}}
	me := chess.White
	if side == "black" {
		me = chess.Black
	}
	var add func(p chess.Position, list []*chess.Branch, c *Chapter)
	add = func(p chess.Position, list []*chess.Branch, c *Chapter) {
		key := p.Key()
		n := b.nodes[key]
		if n == nil {
			n = &Node{Pos: p, Key: key, Mine: p.Turn() == me, Chapter: c}
			b.nodes[key] = n
		}
		for _, x := range list {
			m := n.find(x.Move.UCI())
			if m == nil {
				m = &Move{UCI: x.Move.UCI(), SAN: x.SAN, Chapter: c, to: x.After.Key()}
				n.Moves = append(n.Moves, m)
			}
			if m.Glyph == "" {
				m.Glyph = x.Glyph
			}
			if m.Note == "" && x.Note != "" {
				m.Note, m.Chapter = x.Note, c
			}
			if len(m.Marks) == 0 {
				m.Marks = x.Marks
			}
			if n.Mine && m.Weak() {
				continue
			}
			add(x.After, x.Next, c)
		}
	}
	for _, c := range chapters {
		if c.Side == side {
			b.Chapters = append(b.Chapters, c)
			add(c.tree.Start, c.tree.Next, c)
		}
	}
	return b
}

// Empty says that there is no study for this color.
func (b *Book) Empty() bool { return len(b.Chapters) == 0 }

// start returns the first position, or nil.
func (b *Book) start() *Node { p := chess.Start(); return b.nodes[p.Key()] }

// Step is a half-move of a line.
type Step struct {
	UCI  string `json:"uci"`
	SAN  string `json:"san"`
	Mine bool   `json:"mine"`
	node *Node
	move *Move
}

// Lines returns every line from the first move to its last answer of his.
// The main lines come first.
func (b *Book) Lines() [][]Step {
	var out [][]Step
	seen := map[string]bool{}
	var walk func(n *Node, path []Step)
	walk = func(n *Node, path []Step) {
		on := false
		if n != nil && !seen[n.Key] && len(path) < 80 {
			moves := n.Moves
			if n.Mine {
				moves = n.Answers()
			}
			seen[n.Key] = true
			for _, m := range moves {
				on = true
				walk(b.nodes[m.to], append(path[:len(path):len(path)], Step{UCI: m.UCI, SAN: m.SAN, Mine: n.Mine, node: n, move: m}))
			}
			delete(seen, n.Key)
		}
		if on {
			return
		}
		for len(path) > 0 && !path[len(path)-1].Mine {
			path = path[:len(path)-1]
		}
		if len(path) > 0 {
			out = append(out, path)
		}
	}
	walk(b.start(), nil)
	// A line that stops at an unanswered move can be the start of a different one.
	var kept [][]Step
	had := map[string]bool{}
	for i, l := range out {
		k := text(l) + " "
		part := had[k]
		for j, o := range out {
			part = part || j != i && len(o) > len(l) && strings.HasPrefix(text(o)+" ", k)
		}
		if !part {
			had[k] = true
			kept = append(kept, l)
		}
	}
	return kept
}

func text(l []Step) string {
	var s []string
	for _, x := range l {
		s = append(s, x.UCI)
	}
	return strings.Join(s, " ")
}

// Cards returns every position where he has an answer to know, in the order
// of the lines.
func (b *Book) Cards() []*Node {
	var out []*Node
	seen := map[string]bool{}
	for _, l := range b.Lines() {
		for _, s := range l {
			if s.Mine && !seen[s.node.Key] {
				seen[s.node.Key] = true
				out = append(out, s.node)
			}
		}
	}
	return out
}

// GameMove is a half-move of one of his games.
type GameMove struct {
	UCI, SAN string
	Before   chess.Position
}

// Choice is a move that the study has at a place.
type Choice struct {
	UCI   string       `json:"uci"`
	SAN   string       `json:"san"`
	Note  string       `json:"note,omitempty"`
	Marks []chess.Mark `json:"marks,omitempty"`
	// Line goes on from here in the study.
	Line []string `json:"line"`
}

// Trace says where a game left the studies.
type Trace struct {
	// By is you, opponent, end (the study stops there), or none (all of the
	// game is in the study).
	By     string `json:"by"`
	Ply    int    `json:"ply"`   // the half-move that left, from 1
	Known  int    `json:"known"` // half-moves that are in the study
	Played string `json:"played,omitempty"`
	// Weak is set when the study has the played move, and calls it bad.
	Weak    bool     `json:"weak"`
	Study   []Choice `json:"study"`
	Chapter string   `json:"chapter,omitempty"`
	URL     string   `json:"url,omitempty"`
	// Older is set when he wrote the chapter after this game.
	Older bool `json:"older"`
}

// Follow walks through a game of his. It takes the last position that both
// have, so a different order of moves is no departure.
func (b *Book) Follow(moves []GameMove, played time.Time) *Trace {
	if b.start() == nil || len(moves) == 0 {
		return nil
	}
	at := -1
	for i, m := range moves {
		if b.nodes[m.Before.Key()] != nil {
			at = i
		}
	}
	if at < 0 {
		return nil // a game from a set position
	}
	n, m := b.nodes[moves[at].Before.Key()], moves[at]
	t := &Trace{Ply: at + 1, Known: at, Played: m.SAN, Study: []Choice{}, Chapter: n.Chapter.Name, URL: n.Chapter.URL, Older: played.Before(n.Chapter.Written)}
	have := n.find(m.UCI)
	switch {
	case have != nil && !(n.Mine && have.Weak()):
		// The book has the move, and nothing after it: the game ended there.
		if at == len(moves)-1 {
			return &Trace{By: "none", Known: len(moves), Study: []Choice{}, Chapter: t.Chapter, URL: t.URL, Older: t.Older}
		}
		return nil
	case len(n.Moves) == 0:
		t.By = "end"
	case n.Mine:
		t.By = "you"
		t.Weak = have != nil
		for _, a := range n.Answers() {
			c := Choice{UCI: a.UCI, SAN: a.SAN, Note: a.Note, Marks: a.Marks, Line: b.main(n, a)}
			t.Study = append(t.Study, c)
			if len(t.Study) == 1 {
				t.Chapter, t.URL, t.Older = a.Chapter.Name, a.Chapter.URL, played.Before(a.Chapter.Written)
			}
		}
		if len(t.Study) == 0 {
			t.By = "end"
		}
	default:
		t.By = "opponent"
	}
	return t
}

// main returns the main line of the book from a move on, that move first.
func (b *Book) main(n *Node, m *Move) []string {
	out := []string{}
	seen := map[string]bool{}
	for n != nil && m != nil && !seen[n.Key] {
		seen[n.Key] = true
		out = append(out, m.SAN)
		n, m = b.nodes[m.to], nil
		if n != nil && n.Mine {
			if a := n.Answers(); len(a) > 0 {
				m = a[0]
			}
		} else if n != nil && len(n.Moves) > 0 {
			m = n.Moves[0]
		}
	}
	return out
}

// Met counts what his opponents and he played: position, then move.
type Met map[string]map[string]*Seen

// Seen is how often a move came in his games, and how they ended.
type Seen struct {
	Games, Wins, Draws int
	Last               int64 // the newest game
}

// Add counts one game; games must come oldest first.
func (t Met) Add(id int64, outcome string, moves []GameMove) {
	for i, m := range moves {
		if i == 30 {
			break
		}
		key := m.Before.Key()
		if t[key] == nil {
			t[key] = map[string]*Seen{}
		}
		s := t[key][m.UCI]
		if s == nil {
			s = &Seen{}
			t[key][m.UCI] = s
		}
		s.Games++
		s.Last = id
		switch outcome {
		case "win":
			s.Wins++
		case "draw":
			s.Draws++
		}
	}
}

func (t Met) total(key string) (n int) {
	for _, s := range t[key] {
		n += s.Games
	}
	return n
}

func sortGaps(g []Gap) {
	sort.SliceStable(g, func(i, j int) bool { return g[i].Share > g[j].Share })
}
