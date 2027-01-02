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
	"sync"
	"time"

	"github.com/Gautam-J/chess-review/internal/chess"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/insights"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
)

// Source is a site that games come from.
type Source interface {
	Games(ctx context.Context, user, cursor string, add func(store.NewGameInput) error) (next string, err error)
}

// late is a site that can be behind with a new game, and has a small request
// for it.
type late interface {
	Newest(ctx context.Context, user string, add func(store.NewGameInput) error) error
}

// gaps are the waits between the looks for a late game: an hour together. The
// documents of Chess.com say that an answer is made new within 12 hours, and
// mostly it takes minutes.
var gaps = func() (g []time.Duration) {
	for _, x := range []struct{ n, minutes int }{{5, 1}, {5, 2}, {9, 5}} {
		for range x.n {
			g = append(g, time.Duration(x.minutes)*time.Minute)
		}
	}
	return g
}()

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
	// Gaps are the waits between the looks for a late game; nil is an hour of them.
	Gaps []time.Duration

	sync chan struct{}
	wake chan struct{}

	mu sync.Mutex
	// asked is when he asked, zero when the answer is here.
	asked time.Time
	// pressed is the last time that he asked.
	pressed time.Time
	left    []time.Duration // the gaps to come
	again   time.Time       // the next look for a late game, zero without one
	until   time.Time
	gaveUp  time.Time
}

// Init must be called before Run.
func (w *Worker) Init() {
	w.sync, w.wake = make(chan struct{}, 1), make(chan struct{}, 1)
	if w.Gaps == nil {
		w.Gaps = gaps
	}
}

func nudge(c chan struct{}) {
	select {
	case c <- struct{}{}:
	default:
	}
}

// Look asks for an import now, because he waits for a game. If it is late, the
// worker goes on looking for it. Asking twice within seconds is asking once.
func (w *Worker) Look() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if time.Since(w.pressed) < 15*time.Second {
		return
	}
	w.pressed, w.asked = time.Now(), time.Now()
	nudge(w.sync)
}

// Looking says where the search for a new game stands.
func (w *Worker) Looking() (l store.Looking) {
	w.mu.Lock()
	defer w.mu.Unlock()
	l.Checking = !w.asked.IsZero()
	if !w.again.IsZero() {
		until := w.until
		l.Until = &until
	}
	l.GaveUp = !w.gaveUp.IsZero() && time.Since(w.gaveUp) < 12*time.Hour
	return l
}

// looked notes the end of a look: with a new game the search is over, and
// without one it starts if he asked, or goes on.
func (w *Worker) looked(added int, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	asked := !w.asked.IsZero()
	w.asked = time.Time{}
	switch {
	case added > 0:
		w.left, w.again, w.gaveUp = nil, time.Time{}, time.Time{}
		return
	case asked && w.late() != nil:
		w.left, w.gaveUp, w.until = w.Gaps, time.Time{}, time.Now()
		for _, g := range w.left {
			w.until = w.until.Add(g)
		}
	case w.again.IsZero():
		return
	}
	if len(w.left) == 0 {
		w.again, w.gaveUp = time.Time{}, time.Now()
		return
	}
	gap := w.left[0]
	w.left = w.left[1:]
	if errors.Is(err, lichess.ErrBusy) {
		// It asked for time: this look waits for as long as the next few.
		for len(w.left) > 0 && gap < 10*time.Minute {
			gap, w.left = gap+w.left[0], w.left[1:]
		}
	}
	w.again = time.Now().Add(gap)
}

// late is his account on a site that can be behind.
func (w *Worker) late() *Account {
	for i, a := range w.Accounts {
		if _, ok := a.Client.(late); ok {
			return &w.Accounts[i]
		}
	}
	return nil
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
	// Games that are here twice from before.
	if n, err := w.Store.JoinDoubles(ctx); err != nil && ctx.Err() == nil {
		slog.Warn("pasted games that a site gave too", "err", err)
	} else if n > 0 {
		slog.Info("joined pasted games with the same ones of a site", "games", n)
	}
	for {
		added := 0
		var failed error
		for _, a := range w.Accounts {
			n, err := w.importFrom(ctx, a)
			if err != nil && ctx.Err() == nil {
				slog.Warn("import failed", "source", a.Source, "err", err)
			}
			added, failed = added+n, errors.Join(failed, err)
			if !errors.Is(err, lichess.ErrBusy) {
				w.rate(ctx, a)
			}
		}
		w.looked(added, failed)
		if w.Studies != nil {
			if err := w.Studies.Sync(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("import failed", "source", "studies", "err", err)
			}
		}
		if !w.between(ctx) {
			return
		}
	}
}

// between waits for the next import, and looks for a late game meanwhile. It
// returns false when ctx ended.
func (w *Worker) between(ctx context.Context) bool {
	whole := time.Now().Add(w.Every)
	for {
		w.mu.Lock()
		next := w.again
		w.mu.Unlock()
		soon := !next.IsZero() && next.Before(whole)
		if !soon {
			next = whole
		}
		select {
		case <-ctx.Done():
			return false
		case <-w.sync:
			return true
		case <-time.After(time.Until(next)):
		}
		if !soon {
			return true
		}
		a := w.late()
		n, err := w.take(ctx, *a, store.NewGame, func(add func(store.NewGameInput) error) (string, error) {
			return "", a.Client.(late).Newest(ctx, a.User, add)
		})
		if err != nil && ctx.Err() == nil {
			slog.Warn("no answer about a late game", "source", a.Source, "err", err)
		}
		if n > 0 {
			w.rate(ctx, *a)
		}
		w.looked(n, err)
	}
}

// rater is a site that says what his ratings are now.
type rater interface {
	Ratings(ctx context.Context, user string) ([]insights.Rating, error)
}

// rate keeps his ratings on a site. Without an answer the last ones stay, and
// the games do not wait for it.
func (w *Worker) rate(ctx context.Context, a Account) {
	c, ok := a.Client.(rater)
	if !ok {
		return
	}
	short, done := context.WithTimeout(ctx, 30*time.Second)
	defer done()
	list, err := c.Ratings(short, a.User)
	if err == nil {
		err = w.Store.SaveRatings(ctx, a.Source, list)
	}
	if err != nil && ctx.Err() == nil {
		slog.Warn("no ratings", "source", a.Source, "err", err)
	}
}

// importFrom gets the games of an account since the last time, and returns how
// many are new.
func (w *Worker) importFrom(ctx context.Context, a Account) (int, error) {
	state, err := w.Store.SyncState(ctx, a.Source)
	if err != nil {
		return 0, err
	}
	priority := store.NewGame
	if state.Cursor == "" {
		priority = store.Backlog
	}
	return w.take(ctx, a, priority, func(add func(store.NewGameInput) error) (string, error) {
		return a.Client.Games(ctx, a.User, state.Cursor, add)
	})
}

func (w *Worker) take(ctx context.Context, a Account, priority int, games func(add func(store.NewGameInput) error) (string, error)) (int, error) {
	n := 0
	next, err := games(func(in store.NewGameInput) error {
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
		return n, ctx.Err()
	}
	if n > 0 {
		slog.Info("games imported", "source", a.Source, "new", n)
		w.Wake()
	}
	return n, errors.Join(err, w.Store.SyncDone(ctx, a.Source, next, n, err))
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
