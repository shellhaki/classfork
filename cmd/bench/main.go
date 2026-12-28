// Command bench forks one live machine many times, and prints how long it took
// and how much memory it used. It removes everything it made, also on Ctrl+C.
//
// The numbers mean nothing against virtax's fake server, which never changes
// its memory figures. Only a run against a real server counts, and its output
// belongs in docs/results.md with the server type and date.
//
// With -backend boxd it drives the boxd CLI instead: that needs the boxd CLI
// signed in and a lesson-ready snapshot on the org, and org machine limits
// may block forks before any timing happens.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"slices"
	"sync"
	"time"

	"github.com/shellhaki/classfork/internal/machines"
	virtax "github.com/shellhaki/classfork/sdk/go"
)

func main() {
	count := flag.Int("n", 30, "how many machines to fork")
	backend := flag.String("backend", "virtax", "backend: virtax or boxd")
	work := flag.Bool("work", false, "also measure memory while every machine does the same work (virtax only)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *backend, *count, *work); err != nil {
		log.Fatal(err)
	}
}

// How long machines run before their memory is read. Run bench on the server
// itself: from elsewhere the figure comes from virtax and can be out of date.
const settle = 15 * time.Second

// What a student's machine does in -work: change some files, run a small
// program, then keep 50 MiB of random bytes, which no two machines share.
const workload = `import os, pathlib, subprocess, time
home = pathlib.Path("/home/student/bench")
home.mkdir(exist_ok=True)
for i in range(200):
    (home / f"note{i}.txt").write_text(f"line {i}\n" * 100)
subprocess.run(["python3", "-c", "print(sum(i * i for i in range(2_000_000)))"], check=True, stdout=subprocess.DEVNULL)
data = os.urandom(50 << 20)
(home / "ready").touch()
time.sleep(600)
`

func startWork(ctx context.Context, client *virtax.Client, ref machines.Ref) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	done, err := client.Inside.Run(ctx, virtax.MachineID(ref.Machine), virtax.Command{
		// The machine is removed afterwards, and the work ends with it.
		Args: []string{"sh", "-c", `setsid python3 -c "$1" >/tmp/bench.log 2>&1 </dev/null &
			for i in $(seq 300); do [ -e /home/student/bench/ready ] && exit 0; sleep 0.1; done
			cat /tmp/bench.log >&2; exit 1`, "sh", workload},
	})
	if err != nil {
		return err
	}
	if done.Code != 0 {
		return fmt.Errorf("the work on %s ended with code %d: %s", ref.Machine, done.Code, done.Stderr)
	}
	return nil
}

func run(ctx context.Context, backend string, count int, work bool) (err error) {
	if count < 1 {
		return errors.New("-n must be at least 1")
	}
	if work && backend != "virtax" {
		return errors.New("-work needs -backend virtax")
	}
	var m machines.Machines
	var client *virtax.Client
	switch backend {
	case "virtax":
		client, err = virtax.Connect(ctx, virtax.Options{}) // VIRTAX_API and VIRTAX_API_KEY
		if err != nil {
			return err
		}
		defer client.Close()
		m = machines.New(client)
	case "boxd":
		// Same teacher -> capture -> fork flow, over the boxd CLI.
		m = machines.NewBoxd()
	default:
		return fmt.Errorf("unknown backend %q: want virtax or boxd", backend)
	}

	var made []machines.Ref
	var point machines.PointRef
	defer func() {
		clean, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		for _, ref := range made {
			err = errors.Join(err, m.RemoveMachine(clean, ref))
		}
		if point.Point != "" {
			err = errors.Join(err, m.RemovePoint(clean, point))
		}
	}()

	teacher, err := m.StartTeacher(ctx, "bench-teacher")
	if err != nil {
		return err
	}
	made = append(made, teacher)

	before, err := m.ReadMemory(ctx)
	if err != nil {
		return err
	}

	captureStart := time.Now()
	if point, err = m.CaptureLesson(ctx, teacher); err != nil {
		return err
	}
	captureDur := time.Since(captureStart)

	var mu sync.Mutex
	var wg sync.WaitGroup
	var times []time.Duration
	var failed error
	slots := make(chan struct{}, 5) // five at a time
	started := time.Now()
	for i := range count {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			from := time.Now()
			ref, err := m.ForkStudent(ctx, point, fmt.Sprintf("bench-%d", i))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed = errors.Join(failed, err)
				return
			}
			made, times = append(made, ref), append(times, time.Since(from))
		})
	}
	wg.Wait()
	all := time.Since(started)
	if failed != nil {
		return failed
	}
	if len(times) == 0 {
		return errors.New("no fork finished")
	}

	select { // let the server report its memory
	case <-time.After(settle):
	case <-ctx.Done():
		return ctx.Err()
	}

	after, err := m.ReadMemory(ctx)
	if err != nil {
		return err
	}

	var busy machines.Memory
	if work {
		var jobs sync.WaitGroup
		for _, ref := range made[1:] { // the first is the teacher's
			jobs.Go(func() {
				if err := startWork(ctx, client, ref); err != nil {
					mu.Lock()
					failed = errors.Join(failed, err)
					mu.Unlock()
				}
			})
		}
		jobs.Wait()
		if failed != nil {
			return failed
		}
		select {
		case <-time.After(settle):
		case <-ctx.Done():
			return ctx.Err()
		}
		if busy, err = m.ReadMemory(ctx); err != nil {
			return err
		}
	}

	slices.Sort(times)
	gib := func(a, b uint64) float64 { return (float64(a) - float64(b)) / (1 << 30) }
	fmt.Printf("backend                    %s\n", backend)
	fmt.Printf("forks                  %d\n", count)
	fmt.Printf("capture lesson             %s\n", captureDur.Round(time.Millisecond))
	fmt.Printf("whole class                  %s\n", all.Round(time.Millisecond))
	fmt.Printf("one fork, middle             %s\n", times[len(times)/2].Round(time.Millisecond))
	fmt.Printf("one fork, slowest            %s\n", times[len(times)-1].Round(time.Millisecond))
	fmt.Printf("RAM promised (GiB)           %.2f\n", gib(after.Given, before.Given))
	if backend == "boxd" {
		// The boxd CLI exposes no host used figure, so Used is 0 meaning
		// unknown; printing a 0.00 GiB delta would claim zero usage.
		fmt.Printf("RAM really used (GiB)        n/a\n")
	} else {
		fmt.Printf("RAM really used (GiB)        %.2f\n", gib(after.Used, before.Used))
		mib := func(bytes uint64) uint64 { return bytes >> 20 }
		fmt.Printf("server RAM in use before forks (MiB)  %d\n", mib(before.Used))
		fmt.Printf("server RAM in use after forks (MiB)   %d\n", mib(after.Used))
		if work {
			fmt.Printf("server RAM in use during work (MiB)   %d\n", mib(busy.Used))
		}
	}
	return nil
}
