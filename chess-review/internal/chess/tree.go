package chess

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Mark is an arrow, or a circle when To is empty, that a comment draws.
type Mark struct {
	Color string `json:"color"` // green, red, yellow, blue
	From  string `json:"from"`
	To    string `json:"to,omitempty"`
}

// Branch is a move of a study, with its comment and every move after it. The
// first of Next goes on with the line, the others are variations.
type Branch struct {
	Move  Move
	SAN   string
	After Position
	// Glyph is the judgement on the move: ! ? !! ?? !? ?! or nothing.
	Glyph string
	Note  string
	Marks []Mark
	Next  []*Branch
}

// Tree is a PGN with its variations and comments.
type Tree struct {
	Tags  map[string]string
	Start Position
	Note  string
	Marks []Mark
	Next  []*Branch
}

var (
	command = regexp.MustCompile(`\[%[^\]]*\]`)
	drawing = regexp.MustCompile(`\[%c[as]l ([^\]]*)\]`)
	shape   = regexp.MustCompile(`^([GRYB])([a-h][1-8])([a-h][1-8])?$`)
	glyphs  = map[string]string{"$1": "!", "$2": "?", "$3": "!!", "$4": "??", "$5": "!?", "$6": "?!"}
	colors  = map[string]string{"G": "green", "R": "red", "Y": "yellow", "B": "blue"}
)

// comment splits a comment into its words and its drawings.
func comment(t string) (note string, marks []Mark) {
	for _, d := range drawing.FindAllStringSubmatch(t, -1) {
		for _, s := range strings.Split(d[1], ",") {
			if m := shape.FindStringSubmatch(strings.TrimSpace(s)); m != nil {
				marks = append(marks, Mark{Color: colors[m[1]], From: m[2], To: m[3]})
			}
		}
	}
	return strings.Join(strings.Fields(command.ReplaceAllString(t, " ")), " "), marks
}

func join(a, b string) string { return strings.TrimSpace(a + " " + b) }

// ParseTree reads one PGN with all its variations, as a Lichess study writes
// it. A chapter without moves is no error.
func ParseTree(text string) (*Tree, error) {
	head, err := ParsePGN(text) // the tags, and the main line for a check
	if err != nil && !errors.Is(err, ErrNoMoves) {
		return nil, err
	}
	t := &Tree{Tags: head.Tags, Start: head.Start}
	var body []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if len(body) == 0 && (tagLine.MatchString(line) || strings.TrimSpace(line) == "") || strings.HasPrefix(line, "%") {
			continue
		}
		body = append(body, line)
	}
	s := strings.Join(body, "\n")

	// path holds the moves up to here; a variation starts one move back.
	var path []*Branch
	var stack [][]*Branch
	var early string // a comment at the start of a variation belongs to its first move
	var earlyMarks []Mark
	fresh := false
	for i := 0; i < len(s); {
		switch ch := s[i]; {
		case ch == '{':
			end := strings.IndexByte(s[i:], '}')
			if end < 0 {
				return nil, errors.New("a comment has no end")
			}
			note, marks := comment(s[i+1 : i+end])
			switch {
			case fresh:
				early, earlyMarks = join(early, note), append(earlyMarks, marks...)
			case len(path) == 0:
				t.Note, t.Marks = join(t.Note, note), append(t.Marks, marks...)
			default:
				b := path[len(path)-1]
				b.Note, b.Marks = join(b.Note, note), append(b.Marks, marks...)
			}
			i += end + 1
		case ch == ';':
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				end = len(s) - i - 1
			}
			i += end + 1
		case ch == '(':
			if len(path) == 0 {
				return nil, errors.New("a variation comes before the first move")
			}
			stack = append(stack, path)
			path = append([]*Branch{}, path[:len(path)-1]...)
			fresh = true
			i++
		case ch == ')':
			if len(stack) == 0 {
				return nil, errors.New("a ) has no (")
			}
			path, stack = stack[len(stack)-1], stack[:len(stack)-1]
			fresh, early, earlyMarks = false, "", nil
			i++
		case ch == ' ' || ch == '\n' || ch == '\t' || ch == '\r' || ch == '}':
			i++
		default:
			end := strings.IndexAny(s[i:], " \n\t\r{}();")
			if end < 0 {
				end = len(s) - i
			}
			tok := s[i : i+end]
			i += end
			switch tok {
			case "1-0", "0-1", "1/2-1/2", "*":
				continue
			}
			if tok[0] == '$' {
				if g := glyphs[tok]; g != "" && len(path) > 0 && !fresh {
					path[len(path)-1].Glyph = g
				}
				continue
			}
			if tok[0] != '0' {
				tok = moveNum.ReplaceAllString(tok, "")
			}
			tok = strings.TrimLeft(tok, ".…")
			if tok == "" {
				continue
			}
			if strings.Trim(tok, "!?") == "" { // a glyph on its own
				if len(path) > 0 && !fresh {
					path[len(path)-1].Glyph = tok
				}
				continue
			}
			pos, next := t.Start, &t.Next
			if len(path) > 0 {
				last := path[len(path)-1]
				pos, next = last.After, &last.Next
			}
			m, err := pos.ParseSAN(tok)
			if err != nil {
				return nil, fmt.Errorf("move %d: %w", len(path)/2+1, err)
			}
			b := &Branch{Move: m, SAN: pos.SAN(m), After: pos.play(m), Glyph: tok[len(strings.TrimRight(tok, "!?")):], Note: early, Marks: earlyMarks}
			fresh, early, earlyMarks = false, "", nil
			*next = append(*next, b)
			path = append(path, b)
		}
	}
	if len(stack) > 0 {
		return nil, errors.New("a variation has no end")
	}
	return t, nil
}
