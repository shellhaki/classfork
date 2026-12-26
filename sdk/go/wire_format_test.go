package virtax

import (
	"context"
	"strings"
	"testing"
	"time"
)

// These run against virtax's own fake, whose failures have the real wire
// format. The Go fake in this package cannot prove them.

func realMachine(t *testing.T) (*Client, MachineID) {
	t.Helper()
	client := startRealFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	disk, err := client.Disk.FromImage(ctx, "docker.io/library/busybox:1", Described{Name: "boot"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Disk.Ready(ctx, disk.ID); err != nil {
		t.Fatal(err)
	}
	machine, err := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Machine.Until(ctx, machine.ID, Running); err != nil {
		t.Fatal(err)
	}
	return client, machine.ID
}

func TestWireAttach(t *testing.T) {
	client, id := realMachine(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for i, wantJoined := range []bool{false, true} {
		var out safeBuffer
		process, joined, err := client.Inside.Attach(ctx, id, shellCommand(&out))
		if err != nil || joined != wantJoined {
			t.Fatalf("attach %d: joined=%v err=%v", i, joined, err)
		}
		if _, err := process.Write([]byte("echo hello\n")); err != nil {
			t.Fatalf("attach %d: write: %v", i, err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for !strings.Contains(out.String(), "hello") {
			if time.Now().After(deadline) {
				t.Fatalf("attach %d: output %q", i, out.String())
			}
			time.Sleep(10 * time.Millisecond)
		}
		_ = process.Close()
	}
}

func TestWireInitFailures(t *testing.T) {
	client, id := realMachine(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	process, err := client.Inside.Join(ctx, id, "nobody", nil, nil)
	if err == nil {
		_, err = process.Wait()
	}
	if codeOf(err) != "no-such-exec" {
		t.Errorf("join a missing command: %v", err)
	}
	if _, err := client.Inside.Exec(ctx, id, shellCommand(&safeBuffer{})); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	process, err = client.Inside.Exec(ctx, id, shellCommand(&safeBuffer{}))
	if err == nil {
		_, err = process.Wait()
	}
	if codeOf(err) != "exec-name-taken" {
		t.Errorf("start a taken name: %v", err)
	}
}
