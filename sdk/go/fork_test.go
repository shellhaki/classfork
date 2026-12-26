package virtax

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Test 1: the whole path against virtax's fake control server.
func TestWholePathRealFake(t *testing.T) {
	client := startRealFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	network, err := client.Network.Create(ctx, Described{Name: "class"})
	if err != nil {
		t.Fatal(err)
	}
	disk, err := client.Disk.FromImage(ctx, "docker.io/library/nginx:1.29", Described{Name: "boot"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Disk.Ready(ctx, disk.ID); err != nil {
		t.Fatal(err)
	}
	egress := &Egress{Everything: false}
	machine, err := client.Machine.Create(ctx, CreateSpec{
		Described: Described{Name: "teacher"},
		From:      FromOCI{Disk: disk.ID},
		Nets:      []Net{{Name: "main", Network: network.ID, Egress: egress}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Machine.Until(ctx, machine.ID, Running); err != nil {
		t.Fatal(err)
	}
	point, err := client.Machine.Capture(ctx, machine.ID, Described{Name: "lesson"})
	if err != nil {
		t.Fatal(err)
	}
	forkNetwork, err := client.Network.Create(ctx, Described{Name: "student"})
	if err != nil {
		t.Fatal(err)
	}
	fork, err := client.Machine.Fork(ctx, point.ID, ForkSpec{
		Described: Described{Name: "student"},
		Nets:      []Net{{Name: "main", Network: forkNetwork.ID, Egress: egress}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Inside.Run(ctx, fork.ID, Command{
		Args: []string{"sh", "-c", "echo hello"}, Terminal: &Size{Columns: 80, Rows: 24},
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = result
	if err := client.Machine.RemoveAll(ctx, fork.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Machine.RemoveAll(ctx, machine.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Point.Remove(ctx, point.ID); err != nil {
		t.Fatal(err)
	}
	points, err := client.Point.List(ctx, Matching{})
	if err != nil {
		t.Fatal(err)
	}
	for _, left := range points {
		if left.ID == point.ID {
			t.Fatal("point left behind")
		}
	}
	if err := client.Network.Remove(ctx, forkNetwork.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Network.Remove(ctx, network.ID); err != nil {
		t.Fatal(err)
	}
}

// Test 1 against the Go fake, where leftovers can be counted exactly.
func TestWholePath(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	network, err := client.Network.Create(ctx, Described{Name: "class"})
	if err != nil {
		t.Fatal(err)
	}
	disk, err := client.Disk.FromImage(ctx, "docker.io/library/nginx:1.29", Described{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Disk.Ready(ctx, disk.ID); err != nil {
		t.Fatal(err)
	}
	machine, err := client.Machine.Create(ctx, CreateSpec{
		From: FromOCI{Disk: disk.ID},
		Nets: []Net{{Name: "main", Network: network.ID, Egress: &Egress{Everything: false}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	point, err := client.Machine.Capture(ctx, machine.ID, Described{})
	if err != nil {
		t.Fatal(err)
	}
	fork, err := client.Machine.Fork(ctx, point.ID, ForkSpec{
		Nets: []Net{{Name: "main", Network: network.ID, Egress: &Egress{Everything: false}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := client.Inside.Run(ctx, fork.ID, Command{Args: []string{"uname", "-a"}})
	if err != nil || result.Code != 0 {
		t.Fatalf("run: %+v %v", result, err)
	}
	if err := client.Machine.RemoveAll(ctx, fork.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Machine.RemoveAll(ctx, machine.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Point.Remove(ctx, point.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Network.Remove(ctx, network.ID); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if len(state.machines)+len(state.disks)+len(state.points)+len(state.networks) != 0 {
		t.Fatalf("left behind: %d machines %d disks %d points %d networks",
			len(state.machines), len(state.disks), len(state.points), len(state.networks))
	}
}

// Test 2: 30 forks of one point at once.
func TestThirtyForksAtOnce(t *testing.T) {
	_, client := startFake(t)
	ctx := context.Background()
	disk, _ := client.Disk.FromImage(ctx, "img", Described{})
	machine, err := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
	if err != nil {
		t.Fatal(err)
	}
	point, err := client.Machine.Capture(ctx, machine.ID, Described{})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	ids := make(chan MachineID, 30)
	errs := make(chan error, 30)
	for i := range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fork, err := client.Machine.Fork(ctx, point.ID, ForkSpec{
				Described: Described{Name: fmt.Sprintf("student-%d", i)},
			})
			if err != nil {
				errs <- err
				return
			}
			if fork.Phase != Running {
				errs <- fmt.Errorf("fork %s is %s", fork.ID, fork.Phase)
				return
			}
			ids <- fork.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	seen := map[MachineID]bool{}
	for id := range ids {
		if seen[id] {
			t.Fatalf("duplicate fork id %s", id)
		}
		seen[id] = true
	}
	if len(seen) != 30 {
		t.Fatalf("got %d forks", len(seen))
	}
}

// Test 3: Fork failing at each step cleans up.
func TestForkFailureCleansUp(t *testing.T) {
	for _, step := range []string{"copy", "create"} {
		t.Run(step, func(t *testing.T) {
			state, client := startFake(t)
			ctx := context.Background()
			disk, _ := client.Disk.FromImage(ctx, "img", Described{})
			machine, _ := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
			point, _ := client.Machine.Capture(ctx, machine.ID, Described{})
			state.mu.Lock()
			before := len(state.disks)
			if step == "copy" {
				state.failCopy = true
			} else {
				state.failCreate = true
			}
			state.mu.Unlock()
			if _, err := client.Machine.Fork(ctx, point.ID, ForkSpec{}); err == nil {
				t.Fatal("fork should have failed")
			}
			state.mu.Lock()
			defer state.mu.Unlock()
			if len(state.disks) != before {
				t.Fatalf("disks before %d after %d", before, len(state.disks))
			}
		})
	}
	t.Run("cancelled", func(t *testing.T) {
		state, client := startFake(t)
		disk, _ := client.Disk.FromImage(context.Background(), "img", Described{})
		machine, _ := client.Machine.Create(context.Background(), CreateSpec{From: FromOCI{Disk: disk.ID}})
		point, _ := client.Machine.Capture(context.Background(), machine.ID, Described{})
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := client.Machine.Fork(ctx, point.ID, ForkSpec{}); err == nil {
			t.Fatal("fork should have failed")
		}
		state.mu.Lock()
		defer state.mu.Unlock()
		if len(state.machines) != 1 {
			t.Fatalf("machines %d", len(state.machines))
		}
	})
}

// Test 4: outcome-unknown on create.
func TestForkOutcomeUnknown(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	disk, _ := client.Disk.FromImage(ctx, "img", Described{})
	machine, _ := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
	point, _ := client.Machine.Capture(ctx, machine.ID, Described{})
	state.mu.Lock()
	state.outcomeUnknown = true
	before := len(state.disks)
	state.mu.Unlock()
	_, err := client.Machine.Fork(ctx, point.ID, ForkSpec{})
	if codeOf(err) != "outcome-unknown" {
		t.Fatalf("code %q err %v", codeOf(err), err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	if len(state.disks) != before+1 {
		t.Fatalf("the copy should be left: before %d after %d", before, len(state.disks))
	}
}
