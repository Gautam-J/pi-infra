// Package chess holds the rules of chess: positions, legal moves, SAN, FEN,
// PGN and static exchange evaluation. It has no dependency, and perft tests
// check the move generator.
package chess

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Color is White or Black.
type Color uint8

const (
	White Color = 0
	Black Color = 1
)

// Other returns the opponent.
func (c Color) Other() Color { return c ^ 1 }

func (c Color) String() string {
	if c == White {
		return "white"
	}
	return "black"
}

// Kind is a piece type without its color.
type Kind uint8

const (
	None Kind = iota
	Pawn
	Knight
	Bishop
	Rook
	Queen
	King
)

// Value is the usual count of a piece in pawns. The king counts 0.
func (k Kind) Value() int { return [...]int{0, 1, 3, 3, 5, 9, 0}[k] }

// Name is the English name of a piece.
func (k Kind) Name() string {
	return [...]string{"", "pawn", "knight", "bishop", "rook", "queen", "king"}[k]
}

const kindLetters = " PNBRQK"

// Piece is a kind and a color; the zero value is an empty square.
type Piece uint8

// NewPiece joins a color and a kind.
func NewPiece(c Color, k Kind) Piece { return Piece(uint8(k) | uint8(c)<<3) }

func (p Piece) Kind() Kind   { return Kind(p & 7) }
func (p Piece) Color() Color { return Color(p >> 3) }

// Square is 0 for a1, 7 for h1, 63 for h8.
type Square int8

const NoSquare Square = -1

func (s Square) File() int { return int(s) & 7 }
func (s Square) Rank() int { return int(s) >> 3 }

func (s Square) String() string {
	if s < 0 {
		return "-"
	}
	return string([]byte{byte('a' + s.File()), byte('1' + s.Rank())})
}

func parseSquare(t string) (Square, bool) {
	if len(t) != 2 || t[0] < 'a' || t[0] > 'h' || t[1] < '1' || t[1] > '8' {
		return NoSquare, false
	}
	return Square(int(t[1]-'1')*8 + int(t[0]-'a')), true
}

// Move is a move from a square to a square, with a promotion piece or None.
type Move struct {
	From, To Square
	Promo    Kind
}

// UCI returns the move as engines write it: e2e4, e7e8q.
func (m Move) UCI() string {
	s := m.From.String() + m.To.String()
	if m.Promo != None {
		s += strings.ToLower(kindLetters[m.Promo : m.Promo+1])
	}
	return s
}

const (
	castleWK = 1 << iota
	castleWQ
	castleBK
	castleBQ
)

// Position is a full position. It is a value: Play returns a new one.
type Position struct {
	board     [64]Piece
	kings     [2]Square
	turn      Color
	castling  uint8
	ep        Square // the square behind a pawn that just moved two squares
	halfmoves int
	fullmove  int
}

// StartFEN is the initial position.
const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// Start returns the initial position.
func Start() Position {
	p, err := ParseFEN(StartFEN)
	if err != nil {
		panic(err)
	}
	return p
}

func (p *Position) Turn() Color               { return p.turn }
func (p *Position) At(s Square) Piece         { return p.board[s] }
func (p *Position) KingSquare(c Color) Square { return p.kings[c] }

// ParseFEN reads a position. The two counters may be missing.
func ParseFEN(fen string) (Position, error) {
	p := Position{ep: NoSquare, fullmove: 1, kings: [2]Square{NoSquare, NoSquare}}
	f := strings.Fields(fen)
	if len(f) < 4 {
		return p, errors.New("fen: fewer than 4 fields")
	}
	ranks := strings.Split(f[0], "/")
	if len(ranks) != 8 {
		return p, errors.New("fen: the board does not have 8 ranks")
	}
	for i, row := range ranks {
		file := 0
		for _, ch := range row {
			if ch >= '1' && ch <= '8' {
				file += int(ch - '0')
				continue
			}
			k := strings.IndexRune(kindLetters, ch&^0x20)
			if k < 1 || file > 7 {
				return p, fmt.Errorf("fen: bad rank %q", row)
			}
			c := White
			if ch >= 'a' {
				c = Black
			}
			s := Square((7-i)*8 + file)
			p.board[s] = NewPiece(c, Kind(k))
			if Kind(k) == King {
				if p.kings[c] != NoSquare {
					return p, errors.New("fen: two kings of one color")
				}
				p.kings[c] = s
			}
			if Kind(k) == Pawn && (i == 0 || i == 7) {
				return p, errors.New("fen: a pawn on the last rank")
			}
			file++
		}
		if file != 8 {
			return p, fmt.Errorf("fen: bad rank %q", row)
		}
	}
	if p.kings[White] == NoSquare || p.kings[Black] == NoSquare {
		return p, errors.New("fen: a king is missing")
	}
	switch f[1] {
	case "w":
	case "b":
		p.turn = Black
	default:
		return p, errors.New("fen: bad side to move")
	}
	for _, ch := range f[2] {
		switch ch {
		case 'K':
			p.castling |= castleWK
		case 'Q':
			p.castling |= castleWQ
		case 'k':
			p.castling |= castleBK
		case 'q':
			p.castling |= castleBQ
		case '-':
		default:
			return p, errors.New("fen: bad castling rights")
		}
	}
	// Rights without the king and rook at home would let castling move air.
	for _, r := range []struct {
		right      uint8
		king, rook Square
		c          Color
	}{{castleWK, 4, 7, White}, {castleWQ, 4, 0, White}, {castleBK, 60, 63, Black}, {castleBQ, 60, 56, Black}} {
		if p.kings[r.c] != r.king || p.board[r.rook] != NewPiece(r.c, Rook) {
			p.castling &^= r.right
		}
	}
	if f[3] != "-" {
		s, ok := parseSquare(f[3])
		if !ok {
			return p, errors.New("fen: bad en passant square")
		}
		p.ep = s
	}
	if len(f) > 4 {
		p.halfmoves, _ = strconv.Atoi(f[4])
	}
	if len(f) > 5 {
		if n, err := strconv.Atoi(f[5]); err == nil && n > 0 {
			p.fullmove = n
		}
	}
	if p.attacked(p.kings[p.turn.Other()], p.turn) {
		return p, errors.New("fen: the side that is not to move is in check")
	}
	return p, nil
}

// FEN writes the position. The en passant square is there only when a pawn
// can take on it, so equal positions give equal text.
func (p *Position) FEN() string {
	return p.Key() + " " + strconv.Itoa(p.halfmoves) + " " + strconv.Itoa(p.fullmove)
}

// Key is the FEN without the two counters. It names a position.
func (p *Position) Key() string {
	var b strings.Builder
	for r := 7; r >= 0; r-- {
		empty := 0
		for f := 0; f < 8; f++ {
			pc := p.board[r*8+f]
			if pc == 0 {
				empty++
				continue
			}
			if empty > 0 {
				b.WriteByte(byte('0' + empty))
				empty = 0
			}
			l := kindLetters[pc.Kind()]
			if pc.Color() == Black {
				l |= 0x20
			}
			b.WriteByte(l)
		}
		if empty > 0 {
			b.WriteByte(byte('0' + empty))
		}
		if r > 0 {
			b.WriteByte('/')
		}
	}
	if p.turn == White {
		b.WriteString(" w ")
	} else {
		b.WriteString(" b ")
	}
	if p.castling == 0 {
		b.WriteByte('-')
	}
	for i, l := range "KQkq" {
		if p.castling&(1<<i) != 0 {
			b.WriteRune(l)
		}
	}
	b.WriteByte(' ')
	if p.epUsable() {
		b.WriteString(p.ep.String())
	} else {
		b.WriteByte('-')
	}
	return b.String()
}

func (p *Position) epUsable() bool {
	if p.ep == NoSquare {
		return false
	}
	for _, m := range p.LegalMoves() {
		if m.To == p.ep && p.board[m.From].Kind() == Pawn && m.From.File() != m.To.File() {
			return true
		}
	}
	return false
}

var (
	knightSteps = [][2]int{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}
	bishopDirs  = [][2]int{{1, 1}, {1, -1}, {-1, -1}, {-1, 1}}
	rookDirs    = [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	allDirs     = append(append([][2]int{}, bishopDirs...), rookDirs...)
)

func step(s Square, d [2]int) Square {
	f, r := s.File()+d[0], s.Rank()+d[1]
	if f < 0 || f > 7 || r < 0 || r > 7 {
		return NoSquare
	}
	return Square(r*8 + f)
}

func pawnDir(c Color) int {
	if c == White {
		return 1
	}
	return -1
}

// attackers calls yield with each square that holds a piece of color by that
// attacks s. It stops when yield returns false.
func (p *Position) attackers(s Square, by Color, yield func(Square) bool) {
	for _, df := range [2]int{-1, 1} {
		if t := step(s, [2]int{df, -pawnDir(by)}); t != NoSquare && p.board[t] == NewPiece(by, Pawn) && !yield(t) {
			return
		}
	}
	for _, d := range knightSteps {
		if t := step(s, d); t != NoSquare && p.board[t] == NewPiece(by, Knight) && !yield(t) {
			return
		}
	}
	for i, d := range allDirs {
		slider := Bishop
		if i >= 4 {
			slider = Rook
		}
		for t, n := step(s, d), 0; t != NoSquare; t, n = step(t, d), n+1 {
			pc := p.board[t]
			if pc == 0 {
				continue
			}
			if k := pc.Kind(); pc.Color() == by && (k == slider || k == Queen || (k == King && n == 0)) && !yield(t) {
				return
			}
			break
		}
	}
}

func (p *Position) attacked(s Square, by Color) bool {
	hit := false
	p.attackers(s, by, func(Square) bool { hit = true; return false })
	return hit
}

// InCheck reports whether the side to move is in check.
func (p *Position) InCheck() bool { return p.attacked(p.kings[p.turn], p.turn.Other()) }

// Attacks returns the squares that the piece on s attacks.
func (p *Position) Attacks(s Square) []Square {
	pc := p.board[s]
	var out []Square
	add := func(dirs [][2]int, slide bool) {
		for _, d := range dirs {
			for t := step(s, d); t != NoSquare; t = step(t, d) {
				out = append(out, t)
				if !slide || p.board[t] != 0 {
					break
				}
			}
		}
	}
	switch pc.Kind() {
	case Pawn:
		dir := pawnDir(pc.Color())
		add([][2]int{{-1, dir}, {1, dir}}, false)
	case Knight:
		add(knightSteps, false)
	case Bishop:
		add(bishopDirs, true)
	case Rook:
		add(rookDirs, true)
	case Queen:
		add(allDirs, true)
	case King:
		add(allDirs, false)
	}
	return out
}

// LegalMoves returns every legal move.
func (p *Position) LegalMoves() []Move {
	out := make([]Move, 0, 48)
	p.pseudo(func(m Move) {
		q := p.play(m)
		if !q.attacked(q.kings[p.turn], q.turn) {
			out = append(out, m)
		}
	})
	return out
}

func (p *Position) pseudo(emit func(Move)) {
	us, them := p.turn, p.turn.Other()
	dir := pawnDir(us)
	pawnTo := func(from, to Square) {
		if r := to.Rank(); r == 0 || r == 7 {
			for _, k := range [...]Kind{Queen, Rook, Bishop, Knight} {
				emit(Move{from, to, k})
			}
			return
		}
		emit(Move{from, to, None})
	}
	for i := range p.board {
		s, pc := Square(i), p.board[i]
		if pc == 0 || pc.Color() != us {
			continue
		}
		if pc.Kind() == Pawn {
			one := step(s, [2]int{0, dir})
			if one != NoSquare && p.board[one] == 0 {
				pawnTo(s, one)
				if home := (us == White && s.Rank() == 1) || (us == Black && s.Rank() == 6); home {
					if two := step(one, [2]int{0, dir}); p.board[two] == 0 {
						emit(Move{s, two, None})
					}
				}
			}
			for _, t := range p.Attacks(s) {
				if q := p.board[t]; (q != 0 && q.Color() == them) || (q == 0 && t == p.ep) {
					pawnTo(s, t)
				}
			}
			continue
		}
		for _, t := range p.Attacks(s) {
			if q := p.board[t]; q == 0 || q.Color() == them {
				emit(Move{s, t, None})
			}
		}
	}
	k := p.kings[us]
	short, long := uint8(castleWK), uint8(castleWQ)
	if us == Black {
		short, long = castleBK, castleBQ
	}
	if p.castling&(short|long) == 0 || p.attacked(k, them) {
		return
	}
	if p.castling&short != 0 && p.board[k+1] == 0 && p.board[k+2] == 0 && !p.attacked(k+1, them) {
		emit(Move{k, k + 2, None})
	}
	if p.castling&long != 0 && p.board[k-1] == 0 && p.board[k-2] == 0 && p.board[k-3] == 0 && !p.attacked(k-1, them) {
		emit(Move{k, k - 2, None})
	}
}

// Captured returns the piece that m takes, or 0.
func (p *Position) Captured(m Move) Piece {
	if pc := p.board[m.To]; pc != 0 {
		return pc
	}
	if m.To == p.ep && p.board[m.From].Kind() == Pawn && m.From.File() != m.To.File() {
		return NewPiece(p.turn.Other(), Pawn)
	}
	return 0
}

// castleLoss holds the rights that go when a move touches a square.
var castleLoss = map[Square]uint8{4: castleWK | castleWQ, 0: castleWQ, 7: castleWK, 60: castleBK | castleBQ, 56: castleBQ, 63: castleBK}

// play makes a move without a check that it is legal.
func (p *Position) play(m Move) Position {
	q := *p
	pc := q.board[m.From]
	capture := p.Captured(m) != 0
	if pc.Kind() == Pawn && m.To == p.ep && capture && q.board[m.To] == 0 {
		q.board[int(m.To)-8*pawnDir(p.turn)] = 0
	}
	q.board[m.From] = 0
	if m.Promo != None {
		q.board[m.To] = NewPiece(p.turn, m.Promo)
	} else {
		q.board[m.To] = pc
	}
	q.ep = NoSquare
	switch pc.Kind() {
	case Pawn:
		if d := int(m.To) - int(m.From); d == 16 || d == -16 {
			q.ep = Square((int(m.From) + int(m.To)) / 2)
		}
	case King:
		q.kings[p.turn] = m.To
		if m.To == m.From+2 {
			q.board[m.From+1], q.board[m.From+3] = q.board[m.From+3], 0
		} else if m.To == m.From-2 {
			q.board[m.From-1], q.board[m.From-4] = q.board[m.From-4], 0
		}
	}
	if q.castling != 0 {
		q.castling &^= castleLoss[m.From] | castleLoss[m.To]
	}
	q.halfmoves++
	if capture || pc.Kind() == Pawn {
		q.halfmoves = 0
	}
	if p.turn == Black {
		q.fullmove++
	}
	q.turn = p.turn.Other()
	return q
}

// ErrIllegal is the error for a move that the rules do not allow.
var ErrIllegal = errors.New("the move is not legal")

// Play makes a legal move and returns the new position.
func (p *Position) Play(m Move) (Position, error) {
	for _, l := range p.LegalMoves() {
		if l == m {
			return p.play(m), nil
		}
	}
	return *p, ErrIllegal
}

// ParseUCI reads a move such as e7e8q and checks that it is legal here. It
// also takes castling written as king takes rook (e1h1).
func (p *Position) ParseUCI(t string) (Move, error) {
	if len(t) < 4 || len(t) > 5 {
		return Move{}, ErrIllegal
	}
	from, ok1 := parseSquare(t[:2])
	to, ok2 := parseSquare(t[2:4])
	if !ok1 || !ok2 {
		return Move{}, ErrIllegal
	}
	m := Move{From: from, To: to}
	if len(t) == 5 {
		k := strings.IndexByte(kindLetters, t[4]&^0x20)
		if k < 1 {
			return Move{}, ErrIllegal
		}
		m.Promo = Kind(k)
	}
	if p.board[from] == NewPiece(p.turn, King) && p.board[to] == NewPiece(p.turn, Rook) {
		if to > from {
			m.To = from + 2
		} else {
			m.To = from - 2
		}
	}
	for _, l := range p.LegalMoves() {
		if l == m {
			return m, nil
		}
	}
	return Move{}, ErrIllegal
}

// Count returns how many pieces of a kind a color has.
func (p *Position) Count(c Color, k Kind) int {
	n := 0
	for _, pc := range p.board {
		if pc == NewPiece(c, k) {
			n++
		}
	}
	return n
}

// Material is the sum of the piece values of a color, in pawns.
func (p *Position) Material(c Color) int {
	n := 0
	for _, pc := range p.board {
		if pc != 0 && pc.Color() == c {
			n += pc.Kind().Value()
		}
	}
	return n
}

// Pieces calls yield with each piece on the board.
func (p *Position) Pieces(yield func(Square, Piece)) {
	for i, pc := range p.board {
		if pc != 0 {
			yield(Square(i), pc)
		}
	}
}

// BestCapture returns the legal capture that wins the most material for the
// side to move once every exchange on that square is played out, and that
// gain in pawns. The gain is 0 when no capture wins anything.
func (p *Position) BestCapture() (Move, int) {
	var best Move
	gain := 0
	for _, m := range p.LegalMoves() {
		if p.Captured(m) == 0 {
			continue
		}
		if g := p.Exchange(m); g > gain {
			best, gain = m, g
		}
	}
	return best, gain
}

// Exchange is the static exchange evaluation of a legal capture: the
// material that the side to move wins when both sides go on taking on that
// square with legal moves, cheapest piece first, and may stop at any time.
func (p *Position) Exchange(m Move) int {
	won := p.Captured(m).Kind().Value()
	if m.Promo != None {
		won += m.Promo.Value() - 1
	}
	q := p.play(m)
	return won - q.recapture(m.To)
}

func (p *Position) recapture(s Square) int {
	var best Move
	value := 100
	for _, m := range p.LegalMoves() {
		if m.To != s {
			continue
		}
		v := p.board[m.From].Kind().Value()
		if p.board[m.From].Kind() == King {
			v = 50 // the king takes last
		}
		if m.Promo != None && m.Promo != Queen {
			continue
		}
		if v < value {
			best, value = m, v
		}
	}
	if value == 100 {
		return 0
	}
	return max(0, p.Exchange(best))
}

// Null returns the position with the other side to move, to ask what the
// opponent threatens. It fails when the side to move is in check.
func (p *Position) Null() (Position, bool) {
	if p.InCheck() {
		return *p, false
	}
	q := *p
	q.turn, q.ep = p.turn.Other(), NoSquare
	return q, true
}
