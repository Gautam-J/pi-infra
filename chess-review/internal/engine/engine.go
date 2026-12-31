// Package engine talks to a UCI chess engine such as Stockfish.
package engine

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Score is an evaluation for the side to move: centipawns, or mate in Mate
// moves (negative: the side to move gets mated) when IsMate is set.
type Score struct {
	CP     int
	Mate   int
	IsMate bool
}

// value orders scores: a mate is worth more than all centipawns, and a quick
// one more than a slow one.
func (s Score) value() int {
	switch {
	case !s.IsMate:
		return s.CP
	case s.Mate > 0:
		return 1_000_000 - s.Mate
	}
	return -1_000_000 - s.Mate
}

// Line is one line of play that the engine found.
type Line struct {
	Score Score
	Depth int
	// PV holds the moves in UCI notation, best first.
	PV []string
	// bound says that the search of this line did not end: the score is only
	// a limit on the real one.
	bound bool
}

// Config says how to run the engine.
type Config struct {
	Path    string
	Threads int
	HashMB  int
}

// Engine is one running engine. It is not safe for concurrent use.
type Engine struct {
	cmd   *exec.Cmd
	in    io.WriteCloser
	lines chan string
	name  string
	multi int
}

const startTimeout = 60 * time.Second

// Start runs the engine and waits until it is ready.
func Start(ctx context.Context, c Config) (*Engine, error) {
	cmd := exec.Command(c.Path)
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	e := &Engine{cmd: cmd, in: in, lines: make(chan string, 256), name: "engine", multi: 1}
	go func() {
		defer close(e.lines)
		s := bufio.NewScanner(out)
		s.Buffer(make([]byte, 1<<16), 1<<20)
		for s.Scan() {
			e.lines <- s.Text()
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	err = e.send("uci")
	if err == nil {
		err = e.until(ctx, func(l string) bool {
			if n, ok := strings.CutPrefix(l, "id name "); ok {
				e.name = n
			}
			return l == "uciok"
		})
	}
	if err == nil {
		err = e.send(fmt.Sprintf("setoption name Threads value %d", max(1, c.Threads)),
			fmt.Sprintf("setoption name Hash value %d", max(1, c.HashMB)))
	}
	if err == nil {
		err = e.NewGame(ctx)
	}
	if err != nil {
		e.Close()
		return nil, fmt.Errorf("engine: start: %w", err)
	}
	return e, nil
}

// Name is the name that the engine gives itself.
func (e *Engine) Name() string { return e.name }

func (e *Engine) send(commands ...string) error {
	for _, c := range commands {
		if _, err := io.WriteString(e.in, c+"\n"); err != nil {
			return err
		}
	}
	return nil
}

var errGone = errors.New("the engine stopped")

func (e *Engine) until(ctx context.Context, done func(string) bool) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case l, ok := <-e.lines:
			if !ok {
				return errGone
			}
			if done(strings.TrimSpace(l)) {
				return nil
			}
		}
	}
}

// NewGame clears what the engine remembers of the game before.
func (e *Engine) NewGame(ctx context.Context) error {
	if err := e.send("ucinewgame", "isready"); err != nil {
		return err
	}
	return e.until(ctx, func(l string) bool { return l == "readyok" })
}

// Analyse searches a position for a number of nodes and returns up to multi
// lines, best first. After an error, ctx's end included, the engine is not
// usable any more: close it.
func (e *Engine) Analyse(ctx context.Context, fen string, nodes, multi int) ([]Line, error) {
	return e.AnalyseMoves(ctx, fen, nil, nodes, multi)
}

// AnalyseMoves does the same for some of the moves of a position, in UCI
// notation. With none, it looks at all of them.
func (e *Engine) AnalyseMoves(ctx context.Context, fen string, moves []string, nodes, multi int) ([]Line, error) {
	if strings.ContainsAny(fen, "\r\n") {
		return nil, errors.New("engine: the position holds a line break")
	}
	if multi != e.multi {
		if err := e.send(fmt.Sprintf("setoption name MultiPV value %d", multi)); err != nil {
			return nil, err
		}
		e.multi = multi
	}
	search := fmt.Sprintf("go nodes %d", nodes)
	if len(moves) > 0 {
		search += " searchmoves " + strings.Join(moves, " ")
	}
	if err := e.send("position fen "+fen, search); err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	var r reports
	err := e.until(ctx, func(l string) bool {
		if n, line, ok := parseInfo(l); ok && n <= multi {
			r.add(n, line)
		}
		return strings.HasPrefix(l, "bestmove")
	})
	if err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	out := r.best()
	if len(out) == 0 {
		return nil, errors.New("engine: no line for the position")
	}
	return out, nil
}

// reports follows a search. The engine reports its lines together, best
// first, again and again. The node limit mostly stops it in the middle of a
// depth: its last report then mixes that depth with the one before, and one
// score in it can be a mere limit. Such lines do not compare, and a list put
// together from two reports can hold a move twice. So the answer is the last
// report in which all lines have the same depth and a real score, best first.
type reports struct {
	now, whole, last []Line
}

func (r *reports) add(n int, l Line) {
	if n == 1 {
		r.now = nil
	}
	if n != len(r.now)+1 {
		return
	}
	r.now = append(r.now, l)
	if len(r.now) >= len(r.last) {
		r.last = r.now
	}
	for i, o := range r.now {
		if o.bound || o.Depth != l.Depth || (i > 0 && o.Score.value() > r.now[i-1].Score.value()) {
			return
		}
	}
	if len(r.now) >= len(r.whole) {
		r.whole = r.now
	}
}

func (r *reports) best() []Line {
	if len(r.whole) < len(r.last) {
		return r.last // stopped before the end of the first depth
	}
	return r.whole
}

// parseInfo reads a line "info depth 12 multipv 1 score cp 31 ... pv e2e4".
func parseInfo(l string) (multipv int, line Line, ok bool) {
	f := strings.Fields(l)
	if len(f) == 0 || f[0] != "info" {
		return 0, line, false
	}
	multipv = 1
	scored := false
	for i := 1; i+1 < len(f); i++ {
		switch f[i] {
		case "string":
			return 0, line, false
		case "lowerbound", "upperbound":
			line.bound = true
		case "depth":
			line.Depth, _ = strconv.Atoi(f[i+1])
		case "multipv":
			multipv, _ = strconv.Atoi(f[i+1])
		case "score":
			if i+2 >= len(f) {
				return 0, line, false
			}
			v, err := strconv.Atoi(f[i+2])
			if err != nil {
				return 0, line, false
			}
			switch f[i+1] {
			case "cp":
				line.Score = Score{CP: v}
			case "mate":
				line.Score = Score{Mate: v, IsMate: true}
			}
			scored = true
		case "pv":
			line.PV = f[i+1:]
			return multipv, line, scored && multipv >= 1
		}
	}
	return 0, line, false
}

// Close stops the engine.
func (e *Engine) Close() {
	e.send("quit")
	e.in.Close()
	go func() {
		for range e.lines { // let the reader end
		}
	}()
	done := make(chan struct{})
	go func() { e.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		e.cmd.Process.Kill()
		<-done
	}
}
