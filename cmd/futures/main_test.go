package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhaki/classfork/internal/machines"
)

// desk stands in for virtax. It runs the real game, and makes a "fork" by giving
// a new game the same dice and the same keys. It shows that the search works,
// not that virtax copies memory: only a real server can show that.
type desk struct {
	machines.Machines // what the search does not use
	mu                sync.Mutex
	next              int
	games             map[string]*process
	points            map[string]string // the keys so far
	failForks         bool
	most              int // points at one time
}

type process struct {
	mu    sync.Mutex
	stdin io.WriteCloser
	stop  func()
	keys  string
	drawn []byte // before anybody looked
	out   io.Writer
}

var pid = regexp.MustCompile(`pid \d+   started \S+`)

func (p *process) Write(b []byte) (int, error) { // from the game
	n := len(b)
	p.mu.Lock()
	defer p.mu.Unlock()
	b = pid.ReplaceAll(b, []byte("pid 7   started 12:00:00"))
	if p.out != nil {
		p.out.Write(b)
	} else {
		p.drawn = append(p.drawn, b...)
	}
	return n, nil
}

type seat struct{ *process }

func (s seat) Write(b []byte) (int, error) { // to the game
	s.mu.Lock()
	s.keys += string(b)
	s.mu.Unlock()
	return s.stdin.Write(b)
}
func (s seat) Close() error { s.mu.Lock(); defer s.mu.Unlock(); s.out = nil; return nil }

func (d *desk) add(keys string) (machines.Ref, error) {
	cmd := exec.Command("python3", "game.py", "1")
	p := &process{keys: keys}
	cmd.Stdout, cmd.Stderr = p, os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return machines.Ref{}, err
	}
	if err := cmd.Start(); err != nil {
		return machines.Ref{}, err
	}
	p.stdin, p.stop = stdin, func() { stdin.Close(); cmd.Wait() }
	io.WriteString(stdin, keys)
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next++
	id := fmt.Sprint("machine-", d.next)
	d.games[id] = p
	return machines.Ref{Machine: id}, nil
}

func (d *desk) game(ref machines.Ref) *process {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.games[ref.Machine]
}

func (d *desk) StartTeacher(context.Context, string) (machines.Ref, error) { return d.add("") }
func (d *desk) CaptureLesson(_ context.Context, ref machines.Ref) (machines.PointRef, error) {
	p := d.game(ref)
	p.mu.Lock()
	keys := p.keys
	p.mu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.next++
	id := fmt.Sprint("point-", d.next)
	d.points[id] = keys
	d.most = max(d.most, len(d.points))
	return machines.PointRef{Point: id}, nil
}
func (d *desk) ForkStudent(_ context.Context, from machines.PointRef, name string) (machines.Ref, error) {
	if d.failForks || strings.HasSuffix(name, "-0") { // one in each round always fails
		return machines.Ref{}, errors.New("no room")
	}
	d.mu.Lock()
	keys := d.points[from.Point]
	d.mu.Unlock()
	return d.add(keys)
}
func (d *desk) RemoveMachine(_ context.Context, ref machines.Ref) error {
	d.game(ref).stop()
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.games, ref.Machine)
	return nil
}
func (d *desk) RemovePoint(_ context.Context, ref machines.PointRef) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.points, ref.Point)
	return nil
}
func (d *desk) start(_ context.Context, ref machines.Ref, out io.Writer) (terminal, error) {
	p := d.game(ref)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.out = out
	out.Write(p.drawn)
	return seat{p}, nil
}
func (d *desk) join(_ context.Context, ref machines.Ref, out io.Writer) (terminal, error) {
	p := d.game(ref)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.out = out
	return seat{p}, nil
}

func newSearch(rounds int) (*search, *desk, *bytes.Buffer) {
	d := &desk{games: map[string]*process{}, points: map[string]string{}}
	out := &bytes.Buffer{}
	return &search{Machines: d, terminals: d, rounds: rounds, wide: 6, moves: 20, history: 8, out: out}, d, out
}

func (d *desk) empty(t *testing.T) {
	t.Helper()
	if len(d.games) != 0 || len(d.points) != 0 {
		t.Errorf("left behind: %d machines, %d points", len(d.games), len(d.points))
	}
}

func TestThreeRounds(t *testing.T) {
	s, d, out := newSearch(3)
	var tape bytes.Buffer
	s.rec = newRecorder(&tape)
	if err := s.run(t.Context()); err != nil {
		t.Fatal(err, out)
	}
	t.Log("\n" + out.String())
	// Each round goes on from the one before: 3 rounds of 20 moves.
	if !strings.Contains(out.String(), "moves 60 ") || !strings.Contains(out.String(), "15 forks, 0 rewinds, one running game.") {
		t.Error("the rounds did not build on each other:\n", out)
	}
	d.empty(t)

	// The recording must show every fork and every move that was made.
	kinds := map[string]int{}
	played := map[[2]int]int{}
	lost := map[[2]int]bool{}
	for line := range bytes.Lines(tape.Bytes()) {
		var e event
		if err := json.Unmarshal(line, &e); err != nil {
			t.Fatal(err, string(line))
		}
		kinds[e.Kind]++
		if at := [2]int{e.Round, e.Fork}; e.Kind == "screen" {
			played[at]++
			lost[at] = e.Over
		}
	}
	for kind, want := range map[string]int{"start": 1, "round": 3, "fork": 15, "failed": 3, "freeze": 3, "remove": 3} {
		if kinds[kind] != want {
			t.Errorf("%d %s events, want %d", kinds[kind], kind, want)
		}
	}
	if len(played) != 15 {
		t.Errorf("%d forks played, want 15", len(played))
	}
	for at, n := range played {
		if n != s.moves && !lost[at] { // only a lost game may stop early
			t.Errorf("fork %v has %d moves recorded, want %d", at, n, s.moves)
		}
	}
}

// One fork at a time plays badly, so this game must lose, go back and go on.
func TestRewind(t *testing.T) {
	s, d, out := newSearch(60)
	s.wide, s.history = 2, 3 // the first fork always fails, so one is left
	if err := s.run(t.Context()); err != nil {
		t.Fatal(err, out)
	}
	if !strings.Contains(out.String(), "Back to move") {
		t.Fatal("60 rounds without one dead end:", out)
	}
	if !strings.Contains(out.String(), fmt.Sprintf("%d rewinds", strings.Count(out.String(), "Back to move"))) {
		t.Error("the rewinds were not counted")
	}
	// After a rewind the next round starts at the earlier moment.
	parts := strings.SplitN(out.String(), "Back to move ", 2)
	var back, next int
	fmt.Sscan(parts[1], &back)
	if m := regexp.MustCompile(`moves (\d+)`).FindStringSubmatch(parts[1]); m != nil {
		fmt.Sscan(m[1], &next)
		if next <= back || next > back+s.moves {
			t.Errorf("back to move %d, but the next round ended at %d", back, next)
		}
	}
	if d.most > s.history+1 {
		t.Errorf("%d points were kept at once, want at most %d", d.most, s.history+1)
	}
	d.empty(t)
}

func TestNothingIsLeftBehind(t *testing.T) {
	s, d, _ := newSearch(3)
	d.failForks = true
	if err := s.run(t.Context()); err == nil {
		t.Error("a round without one fork must fail")
	}
	d.empty(t)

	s, d, _ = newSearch(1000)
	ctx, stop := context.WithTimeout(t.Context(), time.Second)
	defer stop()
	if err := s.run(ctx); err == nil {
		t.Error("stopping must end the search")
	}
	d.empty(t)
}

func TestReadScreen(t *testing.T) {
	whole := clear + "score 8   moves 3   keys 5\r\npid 7   started 12:00:00\r\n\r\n 2 . . .\r\n\r\n . 4 . .\r\n\r\n . . 1024 .\r\n\r\n . . . 2\r\n\r\nh left   j down   k up   l right"
	s, ok := readScreen(whole + clear + "score 12   moves 4") // the next one is half drawn
	if !ok || s.keys != 5 || s.score != 8 || s.pid != "7" || s.board[2][2] != 1024 || s.over {
		t.Errorf("%v %+v", ok, s)
	}
	if _, ok := readScreen(whole[:80]); ok {
		t.Error("half a screen was read")
	}
}
