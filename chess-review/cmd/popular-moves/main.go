// Command popular-moves counts what players of a rating band play in the
// opening. It reads a monthly file of database.lichess.org (CC0) and writes
// internal/popular/moves.tsv.gz, which the app embeds:
//
//	curl -s https://database.lichess.org/standard/lichess_db_standard_rated_2026-11.pgn.zst |
//	  head -c 3000000000 | zstd -dcq 2>/dev/null |
//	  go run ./cmd/popular-moves -out internal/popular/moves.tsv.gz
//
// The start of the file is enough: its games are in the order of time.
package main

import (
	"bufio"
	"compress/gzip"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/Gautam-J/chess-review/internal/chess"
)

// node is a position reached by one sequence of moves.
type node struct {
	n    int
	next map[string]*node
}

// ripe is how often a sequence comes before its next moves are kept apart.
// It bounds the memory, and costs the first few games of each branch.
const ripe = 5

func (t *node) add(moves []string) {
	for _, m := range moves {
		t.n++
		if t.next == nil {
			if t.n <= ripe {
				return
			}
			t.next = map[string]*node{}
		}
		c := t.next[m]
		if c == nil {
			c = &node{}
			t.next[m] = c
		}
		t = c
	}
	t.n++
}

// opening returns the first n moves of a line of moves, without numbers,
// marks and comments.
func opening(line string, n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < len(line) && len(out) < n; {
		switch {
		case line[i] == ' ':
			i++
		case line[i] == '{':
			end := strings.IndexByte(line[i:], '}')
			if end < 0 {
				return out
			}
			i += end + 1
		default:
			end := strings.IndexByte(line[i:], ' ')
			if end < 0 {
				end = len(line) - i
			}
			tok := line[i : i+end]
			i += end
			if tok[0] >= '0' && tok[0] <= '9' { // a number or the result
				continue
			}
			out = append(out, strings.TrimRight(tok, "+#!?"))
		}
	}
	return out
}

func main() {
	low := flag.Int("low", 800, "lowest mean rating of the two players")
	high := flag.Int("high", 1300, "highest mean rating")
	plies := flag.Int("plies", 20, "half-moves to count")
	least := flag.Int("least", 40, "games that a position needs")
	out := flag.String("out", "moves.tsv.gz", "the file to write")
	flag.Parse()

	root := &node{}
	games, all := 0, 0
	white, black, take := 0, 0, false
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			break // the end, or the place where the file was cut
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case strings.HasPrefix(line, "[Event "):
			all++
			take = strings.Contains(line, "Blitz") || strings.Contains(line, "Rapid") || strings.Contains(line, "Classical")
			white, black = 0, 0
		case strings.HasPrefix(line, "[WhiteElo "):
			white, _ = strconv.Atoi(strings.Trim(line[10:], `"]`))
		case strings.HasPrefix(line, "[BlackElo "):
			black, _ = strconv.Atoi(strings.Trim(line[10:], `"]`))
		case strings.HasPrefix(line, "1. "):
			if mean := (white + black) / 2; !take || white == 0 || black == 0 || mean < *low || mean > *high {
				continue
			}
			if m := opening(line, *plies); len(m) >= 6 { // not a game that was left at once
				root.add(m)
				if games++; games%200000 == 0 {
					log.Printf("%d of %d games", games, all)
				}
			}
		}
	}

	// Positions that come by different orders of moves count together.
	counts := map[string]map[string]int{}
	var walk func(t *node, p chess.Position)
	walk = func(t *node, p chess.Position) {
		if t.n < *least/2 || t.next == nil {
			return
		}
		key := p.Key()
		if counts[key] == nil {
			counts[key] = map[string]int{}
		}
		for san, c := range t.next {
			m, err := p.ParseSAN(san)
			if err != nil {
				continue
			}
			q, err := p.Play(m)
			if err != nil {
				continue
			}
			counts[key][m.UCI()] += c.n
			walk(c, q)
		}
	}
	walk(root, chess.Start())

	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	z, _ := gzip.NewWriterLevel(f, gzip.BestCompression)
	w := bufio.NewWriter(z)
	fmt.Fprintf(w, "# %d games, mean rating %d to %d\n", games, *low, *high)
	keys := make([]string, 0, len(counts))
	kept := 0
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		total := 0
		type move struct {
			uci string
			n   int
		}
		var moves []move
		for uci, n := range counts[k] {
			total += n
			moves = append(moves, move{uci, n})
		}
		if total < *least {
			continue
		}
		sort.Slice(moves, func(i, j int) bool {
			return moves[i].n > moves[j].n || moves[i].n == moves[j].n && moves[i].uci < moves[j].uci
		})
		fmt.Fprintf(w, "%s\t%d", k, total)
		for _, m := range moves {
			if m.n*200 >= total { // half a percent
				fmt.Fprintf(w, "\t%s %d", m.uci, m.n)
			}
		}
		fmt.Fprintln(w)
		kept++
	}
	for _, c := range []interface{ Close() error }{closer(w.Flush), z, f} {
		if err := c.Close(); err != nil {
			log.Fatal(err)
		}
	}
	log.Printf("%d games of %d, %d positions", games, all, kept)
}

type closer func() error

func (c closer) Close() error { return c() }
