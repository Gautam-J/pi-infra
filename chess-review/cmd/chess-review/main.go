// Command chess-review imports Gautam's chess games, reviews them with
// Stockfish and serves the review app and the coach.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/Gautam-J/chess-review/internal/access"
	"github.com/Gautam-J/chess-review/internal/chesscom"
	"github.com/Gautam-J/chess-review/internal/coach"
	"github.com/Gautam-J/chess-review/internal/engine"
	"github.com/Gautam-J/chess-review/internal/lichess"
	"github.com/Gautam-J/chess-review/internal/repair"
	"github.com/Gautam-J/chess-review/internal/repertoire"
	"github.com/Gautam-J/chess-review/internal/review"
	"github.com/Gautam-J/chess-review/internal/store"
	"github.com/Gautam-J/chess-review/internal/web"
	"github.com/Gautam-J/chess-review/internal/worker"
	"github.com/Gautam-J/chess-review/migrations"
	webui "github.com/Gautam-J/chess-review/web"
)

const usage = `usage: chess-review <command>

  serve                  serve the app on CHESS_LISTEN (127.0.0.1:8700)
  migrate --live         apply the migrations to CHESS_MIGRATE_DATABASE_URL
  migrate down --live    revert the newest migration
  engine                 search one position and print the speed of the engine
  fix-choices            count the games whose lists of top moves repeat a move
  fix-choices --live     correct these lists in CHESS_DATABASE_URL`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "serve":
		err = serve()
	case "migrate":
		err = migrate(os.Args[2:])
	case "engine":
		err = tryEngine()
	case "fix-choices":
		err = fixChoices(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "chess-review %s: %v\n", os.Args[1], err)
		os.Exit(1)
	}
}

func requireEnv(names ...string) ([]string, error) {
	values := make([]string, len(names))
	var missing []string
	for i, n := range names {
		if values[i] = os.Getenv(n); values[i] == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing environment variables: %s", strings.Join(missing, ", "))
	}
	return values, nil
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func envInt(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s is not a number", name)
	}
	return n, nil
}

type settings struct {
	threads, hash, nodes, deep, maxTemp, minFree, every int
}

func readSettings() (s settings, err error) {
	for _, v := range []struct {
		into *int
		name string
		def  int
	}{
		{&s.threads, "CHESS_THREADS", 1}, {&s.hash, "CHESS_HASH_MB", 64},
		{&s.nodes, "CHESS_NODES", 200000}, {&s.deep, "CHESS_DEEP_NODES", 800000},
		{&s.maxTemp, "CHESS_MAX_TEMP", 68}, {&s.minFree, "CHESS_MIN_FREE_MB", 400}, {&s.every, "CHESS_SYNC_MINUTES", 30},
	} {
		if *v.into, err = envInt(v.name, v.def); err != nil {
			return s, err
		}
	}
	if s.nodes < 1000 || s.every < 5 {
		return s, errors.New("CHESS_NODES must be 1000 or more, and CHESS_SYNC_MINUTES 5 or more")
	}
	return s, nil
}

func (s settings) limits() worker.Limits {
	return worker.Limits{MaxTemp: float64(s.maxTemp), ResumeTemp: float64(s.maxTemp) - 6, MinFreeMB: s.minFree,
		TempFile: "/sys/class/thermal/thermal_zone0/temp", MemFile: "/proc/meminfo"}
}

func enginePath() string { return envOr("CHESS_ENGINE", "/usr/games/stockfish") }

func connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("cannot read CHESS_DATABASE_URL") // the error would hold the password
	}
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database: %w", err)
	}
	return pool, nil
}

func serve() error {
	env, err := requireEnv("CHESS_DATABASE_URL", "CF_ACCESS_TEAM", "CHESS_AUD")
	if err != nil {
		return err
	}
	s, err := readSettings()
	if err != nil {
		return err
	}
	zone, err := time.LoadLocation(envOr("CHESS_TIME_ZONE", "Asia/Kolkata"))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := connect(ctx, env[0])
	if err != nil {
		return err
	}
	defer pool.Close()

	users := map[string]string{"lichess": os.Getenv("CHESS_LICHESS_USER"), "chesscom": os.Getenv("CHESS_CHESSCOM_USER")}
	db := store.New(pool, users)
	site := lichess.New()
	lines := &repertoire.Service{Store: db, Lichess: site, User: users["lichess"], Now: time.Now, Zone: zone}
	w := &worker.Worker{
		Store: db, Studies: lines,
		Engine: engine.Config{Path: enginePath(), Threads: s.threads, HashMB: s.hash},
		Budget: review.Budget{Nodes: s.nodes, DeepNodes: s.deep},
		Limits: s.limits(),
		Every:  time.Duration(s.every) * time.Minute,
	}
	if u := users["lichess"]; u != "" {
		w.Accounts = append(w.Accounts, worker.Account{Source: "lichess", User: u, Client: site})
	}
	if u := users["chesscom"]; u != "" {
		w.Accounts = append(w.Accounts, worker.Account{Source: "chesscom", User: u, Client: chesscom.New()})
	}
	w.Init()

	server := &http.Server{
		Handler: web.NewRouter(web.Deps{
			Check:  access.NewCheck("https://"+env[1]+".cloudflareaccess.com", env[2]),
			Static: webui.Dist(), Store: db, Worker: w,
			Coach: &coach.Coach{Store: db, Lichess: site, Now: time.Now, Zone: zone},
			Lines: lines,
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       time.Minute,
	}
	listener, err := net.Listen("tcp", envOr("CHESS_LISTEN", "127.0.0.1:8700"))
	if err != nil {
		return err
	}
	worked := make(chan struct{})
	go func() {
		defer close(worked)
		w.Run(ctx)
	}()
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	slog.Info("chess-review is listening", "addr", listener.Addr().String())
	select {
	case err = <-failed:
		stop()
	case <-ctx.Done():
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		err = server.Shutdown(c)
	}
	<-worked
	return err
}

func migrate(args []string) error {
	rest := slices.DeleteFunc(slices.Clone(args), func(a string) bool { return a == "--live" })
	if len(rest) == len(args) {
		return errors.New("this changes the database of CHESS_MIGRATE_DATABASE_URL; pass --live when that is what you want")
	}
	down := len(rest) == 1 && rest[0] == "down"
	if len(rest) > 0 && !down {
		return fmt.Errorf("unexpected arguments %q", rest)
	}
	env, err := requireEnv("CHESS_MIGRATE_DATABASE_URL")
	if err != nil {
		return err
	}
	db, err := sql.Open("pgx", env[0])
	if err != nil {
		return errors.New("cannot read CHESS_MIGRATE_DATABASE_URL")
	}
	defer db.Close()
	ctx := context.Background()
	if down {
		r, err := migrations.Down(ctx, db)
		if err != nil {
			return err
		}
		fmt.Printf("reverted %d\n", r.Source.Version)
		return nil
	}
	done, err := migrations.Up(ctx, db)
	if err != nil {
		return err
	}
	for _, r := range done {
		fmt.Printf("applied %d\n", r.Source.Version)
	}
	if len(done) == 0 {
		fmt.Println("nothing to apply")
	}
	return nil
}

// tryEngine shows that the engine runs here, and how fast.
func tryEngine() error {
	s, err := readSettings()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	e, err := engine.Start(ctx, engine.Config{Path: enginePath(), Threads: s.threads, HashMB: s.hash})
	if err != nil {
		return err
	}
	defer e.Close()
	const fen = "r1bqk2r/pppp1ppp/2n2n2/2b1p3/2B1P3/2N2N2/PPPP1PPP/R1BQK2R w KQkq - 6 5"
	start := time.Now()
	lines, err := e.Analyse(ctx, fen, s.nodes, 2)
	if err != nil {
		return err
	}
	took := time.Since(start)
	perSecond := float64(s.nodes) / took.Seconds()
	// A game has about 65 positions, and about a third get the deep search.
	game := time.Duration((65*float64(s.nodes) + 22*float64(s.deep)) / perSecond * float64(time.Second))
	fmt.Printf("%s: depth %d, %.0f nodes a second, about %s for a usual game\n", e.Name(), lines[0].Depth, perSecond, game.Round(time.Second))
	return nil
}

// fixChoices corrects the lists of top moves that a version before 3.5
// stored with a repeat. A stop loses at most one game's work: the next run
// goes on with the lists that are left.
func fixChoices(args []string) error {
	live := len(args) == 1 && args[0] == "--live"
	if len(args) > 0 && !live {
		return fmt.Errorf("unexpected arguments %q", args)
	}
	env, err := requireEnv("CHESS_DATABASE_URL")
	if err != nil {
		return err
	}
	s, err := readSettings()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := connect(ctx, env[0])
	if err != nil {
		return err
	}
	defer pool.Close()
	db := store.New(pool, nil)
	ids, err := db.RepeatedChoices(ctx)
	if err != nil {
		return err
	}
	fmt.Printf("%d games with a repeated move\n", len(ids))
	if !live || len(ids) == 0 {
		return nil
	}
	e, err := engine.Start(ctx, engine.Config{Path: enginePath(), Threads: s.threads, HashMB: s.hash})
	if err != nil {
		return err
	}
	defer e.Close()
	start := time.Now()
	r, err := repair.Choices(ctx, db, e, review.Budget{Nodes: s.nodes, DeepNodes: s.deep}, s.limits().Wait,
		func(games, of int, r repair.Report) {
			if games%10 == 0 {
				fmt.Printf("%d of %d games, %d moves, %s\n", games, of, r.Moves, time.Since(start).Round(time.Second))
			}
		})
	for _, l := range r.Labels {
		fmt.Println("label:", l)
	}
	fmt.Printf("corrected %d moves in %d games in %s: %d labels changed, %d positions to practise came and %d went, %d scores capped, %d moves kept their label unchecked, %d skipped\n",
		r.Moves, r.Games, time.Since(start).Round(time.Second), len(r.Labels), r.DrillsOn, r.DrillsOff, r.Capped, r.Kept, r.Skipped)
	return err
}
