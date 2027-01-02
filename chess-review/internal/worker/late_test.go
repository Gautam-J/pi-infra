package worker

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/testdb"
)

// lateSite hands out the new game only after some looks.
type lateSite struct {
	mu           sync.Mutex
	whole, small int
	after        int // the small request that has it; 0 is never
	busy         int // the small requests that are refused, from the first on
	at           []time.Time
}

func (l *lateSite) game(add func(store.NewGameInput) error) error {
	return add(store.NewGameInput{Source: "chesscom", SourceID: "new", PGN: "1. e4 e5 *", White: me, Black: "x", PlayedAt: time.Now()})
}

func (l *lateSite) Games(_ context.Context, _, _ string, _ func(store.NewGameInput) error) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.whole++
	return "2027/01", nil
}

func (l *lateSite) Newest(_ context.Context, _ string, add func(store.NewGameInput) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.small++
	l.at = append(l.at, time.Now())
	if l.small <= l.busy {
		return fmt.Errorf("chess.com: %w", lichess.ErrBusy)
	}
	if l.after > 0 && l.small >= l.after {
		return l.game(add)
	}
	return nil
}

func (l *lateSite) asked() (int, int) { l.mu.Lock(); defer l.mu.Unlock(); return l.whole, l.small }

func TestLateGame(t *testing.T) {
	gaps := func(n int) (g []time.Duration) {
		for range n {
			g = append(g, 40*time.Millisecond)
		}
		return g
	}
	start := func(t *testing.T, s *lateSite, gaps []time.Duration) *Worker {
		ctx, stop := context.WithCancel(context.Background())
		w := &Worker{Store: store.New(testdb.New(t), map[string]string{"chesscom": me}), Accounts: []Account{{"chesscom", me, s}}, Every: time.Hour, Gaps: gaps}
		w.Init()
		done := make(chan struct{})
		go func() { defer close(done); w.syncLoop(ctx) }()
		t.Cleanup(func() { stop(); <-done })
		until(t, func() bool { n, _ := s.asked(); return n == 1 })
		return w
	}
	t.Run("it comes at the third look", func(t *testing.T) {
		s := &lateSite{after: 3}
		w := start(t, s, gaps(10))
		time.Sleep(100 * time.Millisecond)
		if _, small := s.asked(); small != 0 || w.Looking() != (store.Looking{}) {
			t.Fatal("it looks for a late game without being asked")
		}
		for range 5 {
			w.Look()
		}
		if !w.Looking().Checking {
			t.Error("it does not say that it checks")
		}
		until(t, func() bool { return w.Looking().Until != nil })
		until(t, func() bool { return w.Looking() == (store.Looking{}) })
		time.Sleep(150 * time.Millisecond)
		if whole, small := s.asked(); whole != 2 || small != 3 {
			t.Errorf("%d whole and %d small requests, want 2 and 3", whole, small)
		}
		if st, err := w.Store.Status(context.Background()); err != nil || st.Total != 1 {
			t.Errorf("%d games, %v", st.Total, err)
		}
	})
	t.Run("it never comes", func(t *testing.T) {
		s := &lateSite{}
		w := start(t, s, gaps(4))
		w.Look()
		until(t, func() bool { return w.Looking().GaveUp })
		time.Sleep(100 * time.Millisecond)
		if _, small := s.asked(); small != 4 || w.Looking().Until != nil {
			t.Errorf("%d small requests, want 4", small)
		}
	})
	t.Run("it asks for time", func(t *testing.T) {
		s := &lateSite{busy: 1, after: 2}
		w := start(t, s, gaps(6))
		w.Look()
		until(t, func() bool { _, n := s.asked(); return n == 2 })
		if d := s.at[1].Sub(s.at[0]); d < 180*time.Millisecond {
			t.Errorf("it came back after %v, want the five gaps that were left", d)
		}
	})
}

func until(t *testing.T, ok func() bool) {
	t.Helper()
	for range 1500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("it did not happen in 15 seconds")
}

func TestGapsAreAnHour(t *testing.T) {
	sum := time.Duration(0)
	for _, g := range gaps {
		sum += g
	}
	if sum != time.Hour || gaps[0] < time.Minute {
		t.Errorf("%v from %v", sum, gaps)
	}
}
