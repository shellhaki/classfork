// Command futures wins a game by forking the computer it runs on. It starts a
// game of 2048 in one machine, freezes the machine, and forks it many times.
// In every fork the same running game is played on differently. The best fork is
// frozen and forked again, and the others are removed. When every fork loses, it
// goes back to an earlier frozen moment and plays on differently from there.
//
// The game cannot save or undo. Nothing here reads its memory: this program
// joins the terminal the game already runs in, sends keys and reads the screen.
//
// It needs a real server with VIRTAX_API and VIRTAX_API_KEY, and room for -wide
// machines and one more. It removes everything it made, also on Ctrl+C.
package main

import (
	"context"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/shellhaki/classfork/internal/machines"
	virtax "github.com/shellhaki/classfork/sdk/go"
)

//go:embed game.py
var game string

// Every fork has a copy of this kept command, under the same name.
const kept = "futures-game"

func main() {
	rounds := flag.Int("rounds", 3, "how many rounds of forks, at most")
	wide := flag.Int("wide", 24, "how many forks in each round")
	moves := flag.Int("moves", 20, "how many moves each fork plays")
	history := flag.Int("history", 8, "how many frozen moments to keep, to go back to when every fork loses")
	record := flag.String("record", "", "a file to record every move of every fork in, as JSON lines")
	flag.Parse()
	if *rounds < 1 || *wide < 1 || *moves < 1 || *history < 1 {
		log.Fatal("-rounds, -wide, -moves and -history must be at least 1")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client, err := virtax.Connect(ctx, virtax.Options{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()
	s := search{
		Machines: machines.New(client), terminals: inside{client},
		rounds: *rounds, wide: *wide, moves: *moves, history: *history, out: os.Stdout,
	}
	if *record != "" {
		file, err := os.Create(*record)
		if err != nil {
			log.Fatal(err)
		}
		defer file.Close()
		s.rec = newRecorder(file)
	}
	err = s.run(ctx)
	if s.rec != nil {
		err = errors.Join(err, s.rec.err)
	}
	if err != nil {
		log.Print(err)
		client.Close()
		os.Exit(1)
	}
}

type terminal interface {
	io.WriteCloser // Close lets go of it, the game runs on
}

type terminals interface {
	start(ctx context.Context, ref machines.Ref, out io.Writer) (terminal, error)
	join(ctx context.Context, ref machines.Ref, out io.Writer) (terminal, error)
}

type inside struct{ client *virtax.Client }

func (i inside) start(ctx context.Context, ref machines.Ref, out io.Writer) (terminal, error) {
	return i.client.Inside.Exec(ctx, virtax.MachineID(ref.Machine), virtax.Command{
		Args: []string{"python3", "-c", game}, User: "student", Dir: "/home/student",
		Env:      map[string]string{"TERM": "xterm-256color", "HOME": "/home/student"},
		Terminal: &virtax.Size{Columns: 60, Rows: 16}, Stdout: out, Keep: kept,
	})
}

func (i inside) join(ctx context.Context, ref machines.Ref, out io.Writer) (terminal, error) {
	return i.client.Inside.Join(ctx, virtax.MachineID(ref.Machine), kept, out, nil)
}

type search struct {
	machines.Machines
	terminals
	rounds, wide, moves int
	history             int // moments to keep, at least 1
	out                 io.Writer
	rec                 *recorder // or nil

	mu   sync.Mutex
	made map[machines.Ref]bool
}

type future struct {
	ref    machines.Ref
	screen screen
	err    error
}

type moment struct {
	point  machines.PointRef
	screen screen
	depth  int // rounds from the start, without the ones that were undone
}

// At most this many forks are made or removed at once, as in Classfork.
const slots = 5

func each(n int, work func(i int)) {
	free := make(chan struct{}, slots)
	var group sync.WaitGroup
	for i := range n {
		free <- struct{}{}
		group.Go(func() {
			defer func() { <-free }()
			work(i)
		})
	}
	group.Wait()
}

func (s *search) keep(ref machines.Ref) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.made[ref] = true
}

// remove leaves a machine on the list when it fails, for the clean-up at the end.
func (s *search) remove(ctx context.Context, refs []machines.Ref) error {
	failed := make([]error, len(refs))
	each(len(refs), func(i int) {
		if failed[i] = s.RemoveMachine(ctx, refs[i]); failed[i] == nil {
			s.mu.Lock()
			delete(s.made, refs[i])
			s.mu.Unlock()
		}
	})
	return errors.Join(failed...)
}

func (s *search) run(ctx context.Context) (err error) {
	s.made = map[machines.Ref]bool{}
	points := map[machines.PointRef]bool{}
	defer func() {
		// The caller's context may have ended, and nothing may be left behind.
		clean, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Minute)
		defer cancel()
		var left []machines.Ref
		for ref := range s.made {
			left = append(left, ref)
		}
		err = errors.Join(err, s.remove(clean, left))
		for point := range points {
			err = errors.Join(err, s.RemovePoint(clean, point))
		}
	}()

	machine, err := s.StartTeacher(ctx, "futures-first")
	if machine.Machine != "" {
		s.keep(machine)
	}
	if err != nil {
		return fmt.Errorf("start the first machine: %w", err)
	}
	first, err := s.begin(ctx, machine)
	if err != nil {
		return fmt.Errorf("start the game: %w", err)
	}
	fmt.Fprintf(s.out, "%s\n\n", first.text)
	s.rec.screen("start", 0, 0, first)

	// The way here, oldest first. Every moment is a whole frozen computer, and
	// the next round is forked from the last one.
	var past []moment
	freeze := func(ref machines.Ref, now screen, depth int) (time.Duration, error) {
		at := time.Now()
		point, err := s.CaptureLesson(ctx, ref)
		if err != nil {
			return 0, err
		}
		points[point] = true
		past = append(past, moment{point, now, depth})
		return time.Since(at), nil
	}
	forget := func(old []moment) error {
		for _, m := range old {
			if err := s.RemovePoint(ctx, m.point); err != nil {
				return err
			}
			delete(points, m.point)
		}
		return nil
	}
	if _, err := freeze(machine, first, 0); err != nil {
		return fmt.Errorf("freeze the first machine: %w", err)
	}
	if err := s.remove(ctx, []machines.Ref{machine}); err != nil {
		return fmt.Errorf("remove the first machine: %w", err)
	}

	total, rewinds, deepest, misses := 0, 0, 0, 0
	for round := 1; round <= s.rounds; round++ {
		from := past[len(past)-1]
		at := time.Now()
		s.rec.add(event{Kind: "round", Round: round, Moves: from.screen.moves, Points: len(past)})
		futures := make([]future, s.wide)
		each(s.wide, func(i int) {
			futures[i] = s.fork(ctx, from.point, fmt.Sprintf("futures-%d-%d", round, i))
			if futures[i].err == nil {
				s.rec.screen("fork", round, i, from.screen)
			} else {
				s.rec.add(event{Kind: "failed", Round: round, Fork: i})
			}
		})
		forked := time.Since(at)

		// The games are played all at once: waiting for screens costs nothing here.
		at = time.Now()
		var group sync.WaitGroup
		for i := range futures {
			if f := &futures[i]; f.err == nil {
				group.Go(func() {
					seen := func(now screen) { s.rec.screen("screen", round, i, now) }
					f.screen, f.err = s.play(ctx, f.ref, from.screen.keys, seen)
					if f.err != nil {
						s.rec.add(event{Kind: "failed", Round: round, Fork: i})
					}
				})
			}
		}
		group.Wait()
		played := time.Since(at)
		if err := ctx.Err(); err != nil {
			return err
		}

		var winner *future
		best := 0
		var failed []error
		var all []machines.Ref
		ended := 0
		for i := range futures {
			f := &futures[i]
			if f.ref.Machine != "" {
				all = append(all, f.ref)
			}
			if f.err != nil {
				failed = append(failed, f.err)
				continue
			}
			total++
			if f.screen.over {
				ended++
			}
			if winner == nil || f.screen.worth() > winner.screen.worth() {
				winner, best = f, i
			}
		}
		if winner == nil {
			return fmt.Errorf("round %d: every fork failed: %w", round, errors.Join(failed...))
		}
		if winner.screen.pid != first.pid || winner.screen.started != first.started {
			return fmt.Errorf("round %d: this is not the same running game:\n%s", round, winner.screen.text)
		}
		won, lost := winner.screen.top() >= goal, winner.screen.over

		var froze time.Duration
		if !won && !lost {
			if froze, err = freeze(winner.ref, winner.screen, from.depth+1); err != nil {
				return fmt.Errorf("round %d, freeze: %w", round, err)
			}
			s.rec.screen("freeze", round, best, winner.screen)
		}
		// The best one is frozen now, so no machine has to stay.
		at = time.Now()
		if err := s.remove(ctx, all); err != nil {
			return fmt.Errorf("round %d, clean up: %w", round, err)
		}
		removed := time.Since(at)
		s.rec.add(event{Kind: "remove", Round: round, Fork: best, Forks: total})

		ms := func(d time.Duration) time.Duration { return d.Round(time.Millisecond) }
		fmt.Fprintf(s.out, "round %d: %d forks %s, play %s, freeze %s, remove %s. %d lost, %d failed\n%s\n\n",
			round, s.wide-len(failed), ms(forked), ms(played), ms(froze), ms(removed), ended, len(failed), winner.screen.text)
		for _, err := range failed {
			fmt.Fprintln(s.out, "failed:", err)
		}
		if won {
			s.rec.screen("end", round, best, winner.screen)
			fmt.Fprintf(s.out, "%d reached. ", goal)
			break
		}
		if lost {
			// The mistake was made earlier. Each miss goes back twice as far,
			// until the game gets further than ever before.
			misses++
			back := min(1<<min(misses-1, 10), len(past)-1)
			if err := forget(past[len(past)-back:]); err != nil {
				return fmt.Errorf("round %d, rewind: %w", round, err)
			}
			past = past[:len(past)-back]
			rewinds++
			s.rec.screen("rewind", round, 0, past[len(past)-1].screen)
			fmt.Fprintf(s.out, "Every future lost. Back to move %d.\n\n", past[len(past)-1].screen.moves)
			continue
		}
		if depth := from.depth + 1; depth > deepest {
			deepest, misses = depth, 0
		}
		if extra := len(past) - s.history; extra > 0 {
			if err := forget(past[:extra]); err != nil {
				return fmt.Errorf("round %d, clean up: %w", round, err)
			}
			past = past[extra:]
		}
	}
	fmt.Fprintf(s.out, "%d forks, %d rewinds, one running game.\n", total, rewinds)
	return nil
}

func (s *search) fork(ctx context.Context, from machines.PointRef, name string) future {
	ref, err := s.ForkStudent(ctx, from, name)
	if ref.Machine != "" {
		s.keep(ref)
	}
	return future{ref: ref, err: err}
}

func (s *search) begin(ctx context.Context, ref machines.Ref) (screen, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	view := newView()
	t, err := s.start(ctx, ref, view)
	if err != nil {
		return screen{}, err
	}
	defer t.Close()
	return view.wait(ctx, 0)
}
