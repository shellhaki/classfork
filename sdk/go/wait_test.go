package virtax

import (
	"context"
	"errors"
	"testing"
	"time"
)

// Test 14: Until misses no change, survives a broken stream, reports a
// call-off.
func TestUntil(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	id := runningMachine(t, client)

	// A change that happens while waiting is seen.
	state.mu.Lock()
	state.phaseDelay = 100 * time.Millisecond
	state.mu.Unlock()
	if err := client.Machine.Stop(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	machine, err := client.Machine.Until(ctx, id, Stopped)
	if err != nil || machine.Phase != Stopped {
		t.Fatalf("until stopped: %+v %v", machine, err)
	}

	// A broken stream is opened again.
	state.mu.Lock()
	state.phaseDelay = 0
	state.breakEvents = 2
	state.mu.Unlock()
	if err := client.Machine.Wake(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Machine.Until(ctx, id, Running); err != nil {
		t.Fatal(err)
	}

	// A call-off ends the wait.
	state.mu.Lock()
	state.calledOff = true
	state.mu.Unlock()
	if _, err := client.Machine.Until(ctx, id, Paused); codeOf(err) != "called-off" {
		t.Fatalf("called off: %v", err)
	}
	state.mu.Lock()
	state.calledOff = false
	state.mu.Unlock()

	// A removed machine ends the wait, and ctx ends it too.
	if err := client.Machine.RemoveAll(ctx, id); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Machine.Until(ctx, id, Running); codeOf(err) != "no-such-machine" {
		t.Fatalf("removed: %v", err)
	}
	other := runningMachine(t, client)
	waitCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	_, err = client.Machine.Until(waitCtx, other, Paused)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("ctx: %v", err)
	}
}
