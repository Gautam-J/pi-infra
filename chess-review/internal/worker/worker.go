// Package worker imports games and reviews them in the background. It is
// gentle on the Pi: one review at a time, and it waits while the Pi is hot
// or short of memory.
package worker

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Source is a site that games come from.
type Source interface {
	Games(ctx context.Context, user, cursor string, add func(store.NewGameInput) error) (next string, err error)
}

// Studies are his Lichess studies, which come with the games.
type Studies interface {
	Sync(ctx context.Context) error
}

// Account is his account on a site.
type Account struct {
	Source string
	User   string
	Client Source
}

// Limits says when the worker waits. A zero turns a limit off.
type Limits struct {
	MaxTemp    float64 // degrees C: wait above it
	ResumeTemp float64 // go on below it
	MinFreeMB  int     // wait while less memory is available
	// The files to read, for tests.
	TempFile string
	MemFile  string
}

// Worker runs the two loops.
type Worker struct {
	Store    *store.Store
	Accounts []Account
	Studies  Studies // may be nil
	Engine   engine.Config
	Budget   review.Budget
	Limits   Limits
	Every    time.Duration
	// EngineRetry is the wait after the engine did not start; 0 is a minute.
	EngineRetry time.Duration

	sync chan struct{}
	wake chan struct{}
}

// Init must be called before Run.
func (w *Worker) Init() {
	w.sync, w.wake = make(chan struct{}, 1), make(chan struct{}, 1)
}

func nudge(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// SyncNow asks for an import now.
func (w *Worker) SyncNow() { nudge(w.sync) }

// Wake says that the review queue has something new.
func (w *Worker) Wake() { nudge(w.wake) }

// Run works until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.syncLoop(ctx)
	}()
	w.reviewLoop(ctx)
	<-done
}

func (w *Worker) syncLoop(ctx context.Context) {
	for {
		for _, a := range w.Accounts {
			if err := w.importFrom(ctx, a); err != nil && ctx.Err() == nil {
				slog.Warn("import failed", "source", a.Source, "err", err)
			}
		}
		if w.Studies != nil {
			if err := w.Studies.Sync(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("import failed", "source", "studies", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-w.sync:
		case <-time.After(w.Every):
		}
	}
}

func (w *Worker) importFrom(ctx context.Context, a Account) error {
	state, err := w.Store.SyncState(ctx, a.Source)
	if err != nil {
		return err
	}
	priority := store.NewGame
	if state.Cursor == "" {
		priority = store.Backlog
	}
	n := 0
	next, err := a.Client.Games(ctx, a.User, state.Cursor, func(in store.NewGameInput) error {
		_, added, err := w.Store.AddGame(ctx, in, priority)
		if err != nil {
			var broken *store.BadGameError
			if errors.As(err, &broken) {
				// One odd game must not stop the others.
				slog.Warn("game left out", "source", a.Source, "id", in.SourceID, "err", err)
				return nil
			}
			return err
		}
		if added {
			n++
		}
		return nil
	})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if n > 0 {
		slog.Info("games imported", "source", a.Source, "new", n)
		w.Wake()
	}
	return errors.Join(err, w.Store.SyncDone(ctx, a.Source, next, n, err))
}

// idle is how long the engine stays in memory without work.
const idle = 2 * time.Minute

var (
	errPreempted = errors.New("a review that was asked for goes first")
	errNoEngine  = errors.New("the engine does not start")
)

func (w *Worker) engineRetry() time.Duration {
	if w.EngineRetry > 0 {
		return w.EngineRetry
	}
	return time.Minute
}

func (w *Worker) reviewLoop(ctx context.Context) {
	if err := w.Store.RequeueAll(ctx); err != nil {
		slog.Error("review queue", "err", err)
	}
	var e *engine.Engine
	stop := func() {
		if e != nil {
			e.Close()
			e = nil
		}
	}
	defer stop()
	for ctx.Err() == nil {
		job, err := w.next(ctx)
		if err != nil {
			slog.Error("review queue", "err", err)
		}
		if err != nil || job == nil {
			select {
			case <-ctx.Done():
				return
			case <-w.wake:
			case <-time.After(idle):
				stop()
			}
			continue
		}
		if e == nil {
			if e, err = engine.Start(ctx, w.Engine); err != nil {
				e = nil
				// That is no fault of the game: it keeps its place in the queue.
				slog.Error("the engine does not start", "err", err)
				w.finish(ctx, job, errNoEngine)
				wait(ctx, w.engineRetry())
				continue
			}
		}
		start := time.Now()
		err = w.review(ctx, e, job)
		w.finish(ctx, job, err)
		switch {
		case err == nil:
			slog.Info("game reviewed", "game", job.GameID, "took", time.Since(start).Round(time.Second))
		case errors.Is(err, errPreempted), errors.Is(err, store.ErrNotFound):
		default:
			stop() // the engine may be in the middle of a search
		}
	}
}

// next takes a review from the queue. A stop in the middle must not lose one
// that the database has given out already, so it does not cut the query off.
func (w *Worker) next(ctx context.Context) (*store.Job, error) {
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return w.Store.Next(c)
}

// finish stores how a review ended. It works after ctx ended too: the
// service stops, and the review must go back into the queue.
func (w *Worker) finish(ctx context.Context, job *store.Job, failure error) {
	if failure == nil || errors.Is(failure, store.ErrNotFound) {
		return // done, or he deleted the game
	}
	c, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var err error
	if ctx.Err() != nil || errors.Is(failure, errPreempted) || errors.Is(failure, errNoEngine) {
		err = w.Store.Requeue(c, job.GameID)
	} else {
		slog.Error("review failed", "game", job.GameID, "err", failure)
		err = w.Store.Failed(c, job.GameID, failure.Error())
	}
	if err != nil {
		slog.Error("review queue", "err", err)
	}
}

func (w *Worker) review(ctx context.Context, e *engine.Engine, job *store.Job) error {
	g, err := chess.ParsePGN(job.PGN)
	if err != nil {
		return err
	}
	if err := e.NewGame(ctx); err != nil {
		return err
	}
	pause := func(ctx context.Context) error {
		if urgent, err := w.Store.MoreUrgent(ctx, job); err != nil {
			return err
		} else if urgent {
			return errPreempted
		}
		return w.Limits.Wait(ctx)
	}
	last := -1
	progress := func(percent int) {
		if percent > last {
			last = percent
			if err := w.Store.Progress(ctx, job.GameID, percent); err != nil {
				slog.Warn("review progress", "err", err)
			}
		}
	}
	res, err := review.Analyse(ctx, e, g, w.Budget, pause, progress)
	if err != nil {
		return err
	}
	var mistakes []store.Mistake
	if job.MyColor != nil {
		me := chess.White
		if *job.MyColor == "black" {
			me = chess.Black
		}
		mistakes = coach.Mistakes(g, res, me)
	}
	return w.Store.SaveReview(ctx, job.GameID, g, job.TimeControl, res, e.Name(), w.Budget, mistakes)
}

func wait(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// Wait returns when the Pi is cool enough and has memory to spare.
func (l Limits) Wait(ctx context.Context) error {
	hot := false
	for first := true; ; first = false {
		reason := ""
		if t, ok := l.temp(); ok && l.MaxTemp > 0 {
			if t > l.MaxTemp || (hot && t > l.ResumeTemp) {
				hot, reason = true, fmt.Sprintf("%.0f degrees", t)
			}
		}
		if mb, ok := l.freeMB(); ok && mb < l.MinFreeMB {
			reason = fmt.Sprintf("%d MB of memory available", mb)
		}
		if reason == "" {
			return nil
		}
		if first {
			slog.Info("review waits", "reason", reason)
		}
		if err := wait(ctx, 10*time.Second); err != nil {
			return err
		}
	}
}

func (l Limits) temp() (float64, bool) {
	raw, err := os.ReadFile(l.TempFile)
	if err != nil {
		return 0, false // not a Pi
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
	return n / 1000, err == nil
}

func (l Limits) freeMB() (int, bool) {
	f, err := os.Open(l.MemFile)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		var kb int
		if n, _ := fmt.Sscanf(s.Text(), "MemAvailable: %d kB", &kb); n == 1 {
			return kb / 1024, true
		}
	}
	return 0, false
}
