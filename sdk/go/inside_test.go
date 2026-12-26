package virtax

import (
	"context"
	"runtime"
	"sync"
	"testing"
	"time"
)

func runningMachine(t *testing.T, client *Client) MachineID {
	t.Helper()
	ctx := context.Background()
	disk, err := client.Disk.FromImage(ctx, "img", Described{})
	if err != nil {
		t.Fatal(err)
	}
	machine, err := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
	if err != nil {
		t.Fatal(err)
	}
	return machine.ID
}

// Test 7: two goroutines calling Write and Resize together.
func TestWriteResizeTogether(t *testing.T) {
	_, client := startFake(t)
	id := runningMachine(t, client)
	var out safeBuffer
	process, err := client.Inside.Exec(context.Background(), id, Command{
		Args: []string{"sh"}, Terminal: &Size{Columns: 80, Rows: 24}, Stdout: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = process.Write([]byte("echo x\n")) }()
		go func() { defer wg.Done(); _ = process.Resize(Size{Columns: 100, Rows: 30}) }()
	}
	wg.Wait()
	_, _ = process.Write([]byte("exit\n"))
	if _, err := process.Wait(); err != nil {
		t.Fatal(err)
	}
}

// Test 8: a second Join; the first process ends with Taken.
func TestSecondJoinTaken(t *testing.T) {
	state, client := startFake(t)
	id := runningMachine(t, client)
	ctx := context.Background()
	var out safeBuffer
	first, err := client.Inside.Exec(ctx, id, shellCommand(&out))
	if err != nil {
		t.Fatal(err)
	}
	// Exec answers before the fake registers the kept command.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		state.mu.Lock()
		_, registered := state.kept["shell-1"]
		state.mu.Unlock()
		if registered {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	var out2 safeBuffer
	second, err := client.Inside.Join(ctx, id, "shell-1", &out2, nil)
	if err != nil {
		t.Fatal(err)
	}
	exit, err := first.Wait()
	if err != nil || !exit.Taken {
		t.Fatalf("first exit %+v err %v", exit, err)
	}
	_, _ = second.Write([]byte("exit\n"))
	if _, err := second.Wait(); err != nil {
		t.Fatal(err)
	}
}

// Test 9: Close without Wait leaves no goroutine behind.
func TestCloseWithoutWait(t *testing.T) {
	_, client := startFake(t)
	id := runningMachine(t, client)
	before := runtime.NumGoroutine()
	var out safeBuffer
	process, err := client.Inside.Exec(context.Background(), id, Command{
		Args: []string{"sh"}, Terminal: &Size{Columns: 80, Rows: 24}, Stdout: &out,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = process.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= before+2 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("goroutines before %d now %d", before, runtime.NumGoroutine())
}
