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
