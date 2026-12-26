// Command fork forks one point N times, prints the time of each fork with
// the middle and slowest, and always removes what it made, also on Ctrl+C.
//
// Usage: fork <point-id> <network-id> <count>
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"sync"
	"time"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

func main() {
	if len(os.Args) != 4 {
		log.Fatalf("usage: fork <point-id> <network-id> <count>")
	}
	count, err := strconv.Atoi(os.Args[3])
	if err != nil || count < 1 {
		log.Fatalf("count must be a positive number")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	client, err := virtax.Connect(ctx, virtax.Options{})
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	var mu sync.Mutex
	made := []virtax.MachineID{}
	defer func() {
		// Remove what was made even when interrupted, with a fresh context.
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		mu.Lock()
		defer mu.Unlock()
		for _, id := range made {
			if err := client.Machine.RemoveAll(ctx, id); err != nil {
				fmt.Fprintln(os.Stderr, "remove", id, err)
			}
		}
	}()

	times := make([]time.Duration, count)
	var wg sync.WaitGroup
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			machine, err := client.Machine.Fork(ctx, virtax.PointID(os.Args[1]), virtax.ForkSpec{
				Described: virtax.Described{Name: fmt.Sprintf("fork-%d", i)},
				Nets: []virtax.Net{{
					Name: "main", Network: virtax.NetworkID(os.Args[2]),
					Egress: &virtax.Egress{Everything: false},
				}},
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, "fork", i, err)
				return
			}
			times[i] = time.Since(start)
			mu.Lock()
			made = append(made, machine.ID)
			mu.Unlock()
			fmt.Printf("fork %d: %s in %s\n", i, machine.ID, times[i].Round(time.Millisecond))
		}()
	}
	wg.Wait()
	done := []time.Duration{}
	for _, took := range times {
		if took > 0 {
			done = append(done, took)
		}
	}
	if len(done) == 0 {
		log.Fatal("no fork finished")
	}
	sort.Slice(done, func(a, b int) bool { return done[a] < done[b] })
	fmt.Printf("middle %s, slowest %s, of %d\n",
		done[len(done)/2].Round(time.Millisecond), done[len(done)-1].Round(time.Millisecond), len(done))
}
