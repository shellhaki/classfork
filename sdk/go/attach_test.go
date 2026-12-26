package virtax

import (
	"bytes"
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func shellCommand(out *safeBuffer) Command {
	return Command{
		Args: []string{"sh"}, Terminal: &Size{Columns: 80, Rows: 24},
		Stdout: out, Keep: "shell-1",
	}
}

// Test 6: Attach starts when missing, joins when there, survives the late
// failure.
func TestAttach(t *testing.T) {
	_, client := startFake(t)
	ctx := context.Background()
	disk, _ := client.Disk.FromImage(ctx, "img", Described{})
	machine, _ := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})

	var out safeBuffer
	process, joined, err := client.Inside.Attach(ctx, machine.ID, shellCommand(&out))
	if err != nil || joined {
		t.Fatalf("first attach joined=%v err=%v", joined, err)
	}
	_, _ = process.Write([]byte("echo first\n"))
	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(out.String(), "first") && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(out.String(), "first") {
		t.Fatalf("output %q", out.String())
	}
	_ = process.Close()

	var out2 safeBuffer
	second, joined, err := client.Inside.Attach(ctx, machine.ID, shellCommand(&out2))
	if err != nil || !joined {
		t.Fatalf("second attach joined=%v err=%v", joined, err)
	}
	_, _ = second.Write([]byte("exit\n"))
	if _, err := second.Wait(); err != nil {
		t.Fatal(err)
	}
}

// Attach when starting the command answers exec-name-taken, at once and
// late: someone else won the race, so it joins the command that is there.
func TestAttachExecNameTaken(t *testing.T) {
	for _, late := range []bool{false, true} {
		name := "at once"
		if late {
			name = "late"
		}
		t.Run(name, func(t *testing.T) {
			state, client := startFake(t)
			ctx := context.Background()
			disk, _ := client.Disk.FromImage(ctx, "img", Described{})
			machine, _ := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})

			// A kept shell is already running under the name.
			var out safeBuffer
			first, err := client.Inside.Exec(ctx, machine.ID, shellCommand(&out))
			if err != nil {
				t.Fatal(err)
			}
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
			_ = first.Close()

			// The first join says there is none, and starting it then
			// answers exec-name-taken.
			state.mu.Lock()
			state.joinMissing = 1
			if late {
				state.execTakenLate = 1
			} else {
				state.execTakenNow = 1
			}
			state.mu.Unlock()

			var out2 safeBuffer
			process, joined, err := client.Inside.Attach(ctx, machine.ID, shellCommand(&out2))
			if err != nil || !joined {
				t.Fatalf("attach joined=%v err=%v", joined, err)
			}
			_, _ = process.Write([]byte("echo joined\n"))
			deadline = time.Now().Add(2 * time.Second)
			for !strings.Contains(out2.String(), "joined") && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if !strings.Contains(out2.String(), "joined") {
				t.Fatalf("output %q", out2.String())
			}
			_, _ = process.Write([]byte("exit\n"))
			if _, err := process.Wait(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
