package main

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shellhaki/classfork/internal/machines"
)

const goal = 2048

// screen is what the game shows, and all that this program knows of it.
type screen struct {
	text               string
	board              [4][4]int
	score, moves, keys int
	pid, started       string
	over               bool
}

const clear = "\x1b[H\x1b[2J"

// readScreen gives the last whole screen in the output.
func readScreen(output string) (s screen, ok bool) {
	parts := strings.Split(output, clear)
	for i := len(parts) - 1; i > 0; i-- {
		if s, ok = parse(parts[i]); ok {
			return s, true
		}
	}
	return screen{}, false
}

func parse(text string) (s screen, ok bool) {
	text = strings.ReplaceAll(text, "\r", "")
	s.over = strings.Contains(text, "GAME OVER")
	if !s.over && !strings.Contains(text, "l right") {
		return s, false // the last line has not come yet
	}
	s.text = strings.TrimSpace(text)
	rows := 0
	for line := range strings.Lines(s.text) {
		f := strings.Fields(line)
		switch {
		case len(f) == 6 && f[0] == "score":
			s.score, _ = strconv.Atoi(f[1])
			s.moves, _ = strconv.Atoi(f[3])
			s.keys, _ = strconv.Atoi(f[5])
		case len(f) == 4 && f[0] == "pid":
			s.pid, s.started = f[1], f[3]
		case len(f) == 4 && rows < 4:
			for i, tile := range f {
				s.board[rows][i], _ = strconv.Atoi(tile) // "." is 0
			}
			rows++
		}
	}
	return s, rows == 4 && s.pid != ""
}

func (s screen) top() (top int) {
	for _, row := range s.board {
		for _, n := range row {
			top = max(top, n)
		}
	}
	return top
}

// worth says how promising a board looks: big tiles in one corner with the next
// ones beside them, as a snake, and some free space.
func (s screen) worth() float64 {
	if s.top() >= goal {
		return math.Inf(1)
	}
	if s.over {
		return -1
	}
	places := [4][4]float64{{0, 1, 2, 3}, {7, 6, 5, 4}, {8, 9, 10, 11}, {15, 14, 13, 12}}
	best, free := 0.0, 0
	for look := range 8 { // from every corner, along the rows or the columns
		sum := 0.0
		for r := range 4 {
			for c := range 4 {
				y, x := r, c
				if look&1 != 0 {
					y = 3 - y
				}
				if look&2 != 0 {
					x = 3 - x
				}
				if look&4 != 0 {
					y, x = x, y
				}
				sum += float64(s.board[y][x]) * math.Pow(1.5, -places[r][c])
				if look == 0 && s.board[y][x] == 0 {
					free++
				}
			}
		}
		best = max(best, sum)
	}
	return best * (1 + 0.03*float64(free))
}

// view collects what a terminal writes and hands out whole screens.
type view struct {
	mu     sync.Mutex
	output string
	wrote  chan struct{}
}

func newView() *view { return &view{wrote: make(chan struct{}, 1)} }

func (v *view) Write(p []byte) (int, error) {
	v.mu.Lock()
	v.output += string(p)
	if at := strings.LastIndex(v.output, clear); at > 0 {
		if _, whole := parse(v.output[at+len(clear):]); whole {
			v.output = v.output[at:]
		}
	}
	v.mu.Unlock()
	select {
	case v.wrote <- struct{}{}:
	default:
	}
	return len(p), nil
}

// wait answers the first screen that has seen this many keys.
func (v *view) wait(ctx context.Context, keys int) (screen, error) {
	for {
		v.mu.Lock()
		s, ok := readScreen(v.output)
		v.mu.Unlock()
		if ok && s.keys >= keys {
			return s, nil
		}
		select {
		case <-v.wrote:
		case <-ctx.Done():
			return s, fmt.Errorf("no screen after %d keys: %w", keys, context.Cause(ctx))
		}
	}
}

// Mostly down and left keeps the big tiles in one corner. The dice are copied
// with the machine, so only different keys make different futures.
var habits = map[byte]float64{'j': 10, 'h': 10, 'l': 2, 'k': 0.3}

func pick(stuck map[byte]bool) (byte, bool) {
	sum := 0.0
	for _, key := range []byte("jhlk") {
		if !stuck[key] {
			sum += habits[key]
		}
	}
	at := rand.Float64() * sum
	var last byte
	for _, key := range []byte("jhlk") {
		if stuck[key] {
			continue
		}
		if last, at = key, at-habits[key]; at < 0 {
			break
		}
	}
	return last, last != 0
}

// play joins the game that is already running in this machine and plays on. The
// game had seen this many keys when it was frozen, so older screens do not count.
func (s *search) play(ctx context.Context, ref machines.Ref, keys int, seen func(screen)) (screen, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	v := newView()
	t, err := s.join(ctx, ref, v)
	if err != nil {
		return screen{}, err
	}
	defer t.Close()
	// A key the game does not use makes it draw its screen.
	if _, err := t.Write([]byte(" ")); err != nil {
		return screen{}, err
	}
	now, err := v.wait(ctx, keys+1)
	if err != nil {
		return now, err
	}
	stuck := map[byte]bool{} // keys that moved nothing on this board
	for end := now.moves + s.moves; now.moves < end && !now.over && now.top() < goal; {
		key, ok := pick(stuck)
		if !ok {
			return now, fmt.Errorf("no key moves this board:\n%s", now.text)
		}
		if _, err := t.Write([]byte{key}); err != nil {
			return now, err
		}
		next, err := v.wait(ctx, now.keys+1)
		if err != nil {
			return now, err
		}
		if next.moves == now.moves {
			stuck[key] = true
		} else {
			stuck = map[byte]bool{}
			seen(next)
		}
		now = next
	}
	return now, nil
}
