package virtax

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
	insidepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/inside"
)

// These tests exist because breaking the code on purpose once left the
// suite green. Each one names the break it catches.

func forkSetup(t *testing.T) (*fake, *Client, PointID) {
	t.Helper()
	state, client := startFake(t)
	ctx := context.Background()
	disk, _ := client.Disk.FromImage(ctx, "img", Described{})
	machine, _ := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
	point, _ := client.Machine.Capture(ctx, machine.ID, Described{})
	return state, client, point.ID
}

func TestForkCopiesCarryDescribed(t *testing.T) {
	state, client, pointID := forkSetup(t)
	want := Described{Name: "student-ada", Labels: map[string]string{"class": "cs101"}}
	machine, err := client.Machine.Fork(context.Background(), pointID, ForkSpec{Described: want})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Machine.RemoveAll(context.Background(), machine.ID) }()
	state.mu.Lock()
	copies := append([]Described(nil), state.copies...)
	state.mu.Unlock()
	if len(copies) != 1 || !reflect.DeepEqual(copies[0], want) {
		t.Fatalf("copies described %+v, want [%+v]", copies, want)
	}
}

func TestForkOutcomeUnknownListsCopies(t *testing.T) {
	state, client, pointID := forkSetup(t)
	state.mu.Lock()
	state.outcomeUnknown = true
	before := map[string]bool{}
	for id := range state.disks {
		before[id] = true
	}
	state.mu.Unlock()
	_, err := client.Machine.Fork(context.Background(), pointID, ForkSpec{})
	if codeOf(err) != "outcome-unknown" {
		t.Fatalf("code %q err %v", codeOf(err), err)
	}
	state.mu.Lock()
	var copyID string
	for id := range state.disks {
		if !before[id] {
			copyID = id
		}
	}
	state.mu.Unlock()
	if copyID == "" || !strings.Contains(err.Error(), "boot="+copyID) {
		t.Fatalf("error %q does not list copy boot=%s", err, copyID)
	}
}

func TestForkCopyOutcomeUnknownSaysMayBeLeft(t *testing.T) {
	state, client, pointID := forkSetup(t)
	state.mu.Lock()
	state.copyOutcomeUnknown = true
	state.mu.Unlock()
	_, err := client.Machine.Fork(context.Background(), pointID, ForkSpec{})
	if codeOf(err) != "outcome-unknown" || !strings.Contains(err.Error(), "may have been left") {
		t.Fatalf("err %v", err)
	}
}

func TestForkLastDiskRemovalErrorJoined(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	boot, _ := client.Disk.FromImage(ctx, "img", Described{})
	data, _ := client.Disk.FromImage(ctx, "img", Described{})
	teacher, _ := client.Machine.Create(ctx, CreateSpec{
		From:   FromOCI{Disk: boot.ID},
		Blocks: []Block{{Name: "data", Disk: data.ID}},
	})
	point, _ := client.Machine.Capture(ctx, teacher.ID, Described{})
	state.mu.Lock()
	state.forkCalledOff = true
	state.omitBlocksFromLeft = true
	state.failDiskRemove = 1
	state.failDiskRemoveAfter = 1 // RemoveAll's boot copy goes first
	state.mu.Unlock()
	_, err := client.Machine.Fork(ctx, point.ID, ForkSpec{})
	if err == nil || !strings.Contains(err.Error(), "called-off") ||
		!strings.Contains(err.Error(), "disk remove failed") {
		t.Fatalf("err %v, want called-off joined with disk remove failed", err)
	}
}

func TestProcessReadCancelsStream(t *testing.T) {
	cancelled := make(chan struct{})
	process := &Process{
		op:   "Inside.Exec",
		ctx:  context.Background(),
		done: make(chan struct{}),
		cancel: func() {
			select {
			case <-cancelled:
			default:
				close(cancelled)
			}
		},
	}
	process.read(func() (*insidepb.Written, error) {
		return &insidepb.Written{Written: &insidepb.Written_Exited{
			Exited: &insidepb.Exited{Exited: &insidepb.Exited_Code{Code: 0}},
		}}, nil
	}, nil, nil)
	select {
	case <-cancelled:
	default:
		t.Fatal("read loop ended without cancelling the stream")
	}
	if _, err := process.Wait(); err != nil {
		t.Fatal(err)
	}
}

// delayExecSend holds the first Exec send back, so the fake's refusal
// lands before the start message is sent and Exec itself answers
// exec-name-taken, instead of the failure arriving late on the read.
type delayExecSend struct {
	grpc.ClientStream
	delayed *bool
}

func (s delayExecSend) SendMsg(m any) error {
	if !*s.delayed {
		*s.delayed = true
		time.Sleep(300 * time.Millisecond)
	}
	return s.ClientStream.SendMsg(m)
}

func TestAttachExecNameTakenAtOnce(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	id := runningMachine(t, client)
	var out safeBuffer
	first, err := client.Inside.Exec(ctx, id, shellCommand(&out))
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

	delayed := false
	conn, err := grpc.NewClient(state.addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithStreamInterceptor(func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			stream, err := streamer(ctx, desc, cc, method, opts...)
			if err != nil || method != insidepb.Inside_Exec_FullMethodName {
				return stream, err
			}
			return delayExecSend{ClientStream: stream, delayed: &delayed}, nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	slow := &Client{conn: conn, apiKey: "test-key", noLeaderLimit: 10 * time.Second}
	slow.Machine = &MachineService{slow}
	slow.Inside = &InsideService{slow}
	slow.Disk = &DiskService{slow}
	slow.Point = &PointService{slow}
	slow.Network = &NetworkService{slow}
	slow.Cluster = &ClusterService{slow}

	state.mu.Lock()
	state.joinMissing = 1
	state.execTakenNow = 1
	state.mu.Unlock()
	var out2 safeBuffer
	process, joined, err := slow.Inside.Attach(ctx, id, shellCommand(&out2))
	if err != nil || !joined {
		t.Fatalf("attach joined=%v err=%v", joined, err)
	}
	if !delayed {
		t.Fatal("the Exec send was never delayed, so this proved nothing")
	}
	_, _ = process.Write([]byte("exit\n"))
	if _, err := process.Wait(); err != nil {
		t.Fatal(err)
	}
}

func TestAttachResizeAfterJoin(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	id := runningMachine(t, client)
	var out safeBuffer
	first, joined, err := client.Inside.Attach(ctx, id, shellCommand(&out))
	if err != nil || joined {
		t.Fatalf("first attach joined=%v err=%v", joined, err)
	}
	_ = first.Close()
	cmd := shellCommand(&safeBuffer{})
	cmd.Terminal = &Size{Columns: 111, Rows: 33}
	second, joined, err := client.Inside.Attach(ctx, id, cmd)
	if err != nil || !joined {
		t.Fatalf("second attach joined=%v err=%v", joined, err)
	}
	defer func() { _ = second.Close() }()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		state.mu.Lock()
		resizes := append([]Size(nil), state.resizes...)
		state.mu.Unlock()
		for _, size := range resizes {
			if size == *cmd.Terminal {
				return
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("terminal was not resized after joining")
}

func TestOutcomeUnknownNotRetried(t *testing.T) {
	state, client := startFake(t)
	state.mu.Lock()
	state.outcomeUnknownLeft = 1
	state.mu.Unlock()
	_, err := client.Network.Create(context.Background(), Described{})
	if codeOf(err) != "outcome-unknown" {
		t.Fatalf("code %q err %v", codeOf(err), err)
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	creates := 0
	for _, request := range state.requests {
		if request == "Network.Create" {
			creates++
		}
	}
	if creates != 1 || len(state.networks) != 0 {
		t.Fatalf("creates %d networks %d, want one try and nothing made", creates, len(state.networks))
	}
}

func TestUntilMachineRemovedEvent(t *testing.T) {
	state, client := startFake(t)
	id := runningMachine(t, client)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := client.Machine.Until(ctx, id, Paused)
		done <- err
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		state.mu.Lock()
		watching := len(state.watchers)
		state.mu.Unlock()
		if watching > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	state.emit(&clusterpb.Event{What: &clusterpb.Event_MachineRemoved{
		MachineRemoved: &clusterpb.MachineRemoved{Machine: string(id)},
	}})
	select {
	case err := <-done:
		if codeOf(err) != "no-such-machine" {
			t.Fatalf("until removed: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Until ignored the machine_removed event")
	}
}

func TestUntilGetUnavailableRetries(t *testing.T) {
	state, client := startFake(t)
	id := runningMachine(t, client)
	state.mu.Lock()
	state.failGetUnavailable = 2
	state.mu.Unlock()
	machine, err := client.Machine.Until(context.Background(), id, Running)
	if err != nil || machine.Phase != Running {
		t.Fatalf("until with unavailable Get: %+v %v", machine, err)
	}
}
