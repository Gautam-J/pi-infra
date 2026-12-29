package chess

import (
	"fmt"
	"strings"
)

// SAN writes a legal move in standard notation: Nbd7, exd5, O-O, e8=Q#.
func (p *Position) SAN(m Move) string {
	var b strings.Builder
	pc := p.board[m.From]
	switch {
	case pc.Kind() == King && m.To == m.From+2:
		b.WriteString("O-O")
	case pc.Kind() == King && m.To == m.From-2:
		b.WriteString("O-O-O")
	case pc.Kind() == Pawn:
		if m.From.File() != m.To.File() {
			b.WriteByte(byte('a' + m.From.File()))
			b.WriteByte('x')
		}
		b.WriteString(m.To.String())
		if m.Promo != None {
			b.WriteByte('=')
			b.WriteByte(kindLetters[m.Promo])
		}
	default:
		b.WriteByte(kindLetters[pc.Kind()])
		twin, file, rank := false, false, false
		for _, o := range p.LegalMoves() {
			if o.To != m.To || o.From == m.From || p.board[o.From] != pc {
				continue
			}
			twin = true
			file = file || o.From.File() == m.From.File()
			rank = rank || o.From.Rank() == m.From.Rank()
		}
		if twin && (!file || rank) {
			b.WriteByte(byte('a' + m.From.File()))
		}
		if file {
			b.WriteByte(byte('1' + m.From.Rank()))
		}
		if p.board[m.To] != 0 {
			b.WriteByte('x')
		}
		b.WriteString(m.To.String())
	}
	q := p.play(m)
	if q.InCheck() {
		if len(q.LegalMoves()) == 0 {
			b.WriteByte('#')
		} else {
			b.WriteByte('+')
		}
	}
	return b.String()
}

// ParseSAN reads a move in standard notation. It takes the loose forms that
// PGN files hold: 0-0, e8Q, a missing check mark, marks such as !? at the end.
func (p *Position) ParseSAN(t string) (Move, error) {
	s := strings.TrimRight(t, "+#!?")
	s = strings.TrimSuffix(s, "e.p.")
	bad := fmt.Errorf("%q is not a legal move here", t)
	castle := strings.ReplaceAll(s, "0", "O")
	if castle == "O-O" || castle == "O-O-O" {
		to := p.kings[p.turn] + 2
		if castle == "O-O-O" {
			to = p.kings[p.turn] - 2
		}
		m := Move{From: p.kings[p.turn], To: to}
		for _, l := range p.LegalMoves() {
			if l == m && p.board[l.From].Kind() == King {
				return m, nil
			}
		}
		return Move{}, bad
	}
	kind, promo := Pawn, None
	if s != "" {
		if k := strings.IndexByte("  NBRQK", s[0]); k > 1 {
			kind, s = Kind(k), s[1:]
		}
	}
	if kind == Pawn && len(s) > 2 {
		if k := strings.IndexByte("  NBRQ", s[len(s)-1]); k > 1 {
			promo, s = Kind(k), strings.TrimSuffix(s[:len(s)-1], "=")
		}
	}
	s = strings.NewReplacer("x", "", "-", "").Replace(s)
	if len(s) < 2 {
		return Move{}, bad
	}
	to, ok := parseSquare(s[len(s)-2:])
	if !ok {
		return Move{}, bad
	}
	file, rank := -1, -1
	for _, ch := range s[:len(s)-2] {
		switch {
		case ch >= 'a' && ch <= 'h':
			file = int(ch - 'a')
		case ch >= '1' && ch <= '8':
			rank = int(ch - '1')
		default:
			return Move{}, bad
		}
	}
	var found []Move
	for _, m := range p.LegalMoves() {
		if m.To == to && m.Promo == promo && p.board[m.From].Kind() == kind &&
			(file < 0 || m.From.File() == file) && (rank < 0 || m.From.Rank() == rank) {
			found = append(found, m)
		}
	}
	if len(found) != 1 {
		return Move{}, bad
	}
	return found[0], nil
}
