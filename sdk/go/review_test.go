package virtax

import (
	"context"
	"errors"
	"net"
	"runtime"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	clusterstate "github.com/shellhaki/classfork/sdk/go/internal/pb/cluster"
	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
	diskpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/disk"
	insidepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/inside"
	machinepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/machine"
	pointpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/point"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

func serve(t *testing.T, reg func(*grpc.Server)) *Client {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := grpc.NewServer()
	reg(s)
	go s.Serve(l)
	t.Cleanup(s.Stop)
	c, err := Connect(context.Background(), Options{Endpoint: "127.0.0.1", APIKey: "k", port: l.Addr().(*net.TCPAddr).Port})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// A finished Run must leave nothing behind while ctx lives on.
func TestReviewRunLeavesNothing(t *testing.T) {
	c := startRealFake(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d, _ := c.Disk.FromImage(ctx, "docker.io/library/busybox:1", Described{Name: "d"})
	c.Disk.Ready(ctx, d.ID)
	m, err := c.Machine.Create(ctx, CreateSpec{Described: Described{Name: "m"}, From: FromOCI{Disk: d.ID}})
	if err != nil {
		t.Fatal(err)
	}
	c.Machine.Until(ctx, m.ID, Running)
	run := func() {
		if _, err := c.Inside.Run(ctx, m.ID, Command{Args: []string{"true"}}); err != nil {
			t.Fatal(err)
		}
	}
	run()
	time.Sleep(200 * time.Millisecond)
	before := runtime.NumGoroutine()
	for range 100 {
		run()
	}
	time.Sleep(time.Second)
	t.Logf("goroutines %d -> %d", before, runtime.NumGoroutine())
	if runtime.NumGoroutine() > before+10 {
		t.Error("LEAK")
	}
}

type inside struct {
	insidepb.UnimplementedInsideServer
	mode string
}

func (s inside) Exec(st grpc.BidiStreamingServer[insidepb.ExecRequest, insidepb.Written]) error {
	st.Recv()
	switch s.mode {
	case "eof":
		return nil // ends without saying how the command ended
	case "hang":
		<-st.Context().Done()
		return nil
	case "exit":
		st.Send(&insidepb.Written{Written: &insidepb.Written_Exited{Exited: &insidepb.Exited{Exited: &insidepb.Exited_Code{Code: 0}}}})
		return nil
	case "refuse":
		return typedDetailError(codes.InvalidArgument, "the machine has no such user", "virtax.init.NoSuchUser")
	}
	return nil
}
func TestReviewLostStreamIsNotSuccess(t *testing.T) {
	c := serve(t, func(s *grpc.Server) { insidepb.RegisterInsideServer(s, inside{mode: "eof"}) })
	r, err := c.Inside.Run(context.Background(), "mch_1", Command{Args: []string{"x"}})
	t.Logf("%+v %v", r, err)
	if err == nil && r.Code == 0 && r.Signal == "" {
		t.Error("a lost command looks like success")
	}
}
func TestReviewRunEndsWithContext(t *testing.T) {
	c := serve(t, func(s *grpc.Server) { insidepb.RegisterInsideServer(s, inside{mode: "hang"}) })
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := c.Inside.Run(ctx, "mch_1", Command{Args: []string{"x"}})
	t.Log(err)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Error("not ctx.Err()")
	}
}
func TestReviewWriteAfterEnd(t *testing.T) {
	c := serve(t, func(s *grpc.Server) { insidepb.RegisterInsideServer(s, inside{mode: "exit"}) })
	p, _ := c.Inside.Exec(context.Background(), "mch_1", Command{Args: []string{"x"}})
	p.Wait()
	time.Sleep(100 * time.Millisecond)
	_, err := p.Write([]byte("hi"))
	t.Log(err)
	if codeOf(err) == "api-unreachable" {
		t.Error("says the API is unreachable")
	}
}

// Until with nothing answering must say so.
func TestReviewUntilWhenAPIIsDown(t *testing.T) {
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	c, _ := Connect(context.Background(), Options{Endpoint: "127.0.0.1", port: port})
	done := make(chan error, 1)
	go func() { _, err := c.Machine.Until(context.Background(), "mch_1", Running); done <- err }()
	select {
	case err := <-done:
		t.Log(err)
	case <-time.After(20 * time.Second):
		t.Error("Until never returns when the API is down")
	}
}

type evDenied struct {
	clusterpb.UnimplementedClusterServer
}

func (evDenied) Events(*clusterpb.EventsRequest, grpc.ServerStreamingServer[clusterpb.Event]) error {
	return status.Error(codes.PermissionDenied, "no")
}

type mRunning struct {
	machinepb.UnimplementedMachineServer
}

func (mRunning) Get(context.Context, *machinepb.GetRequest) (*clusterstate.Placed, error) {
	return &clusterstate.Placed{Id: "mch_1", Phase: modelpb.Phase_PHASE_STOPPED, Wanted: modelpb.Phase_PHASE_RUNNING}, nil
}
func TestReviewUntilWhenForbidden(t *testing.T) {
	c := serve(t, func(s *grpc.Server) {
		clusterpb.RegisterClusterServer(s, evDenied{})
		machinepb.RegisterMachineServer(s, mRunning{})
	})
	done := make(chan error, 1)
	go func() { _, err := c.Machine.Until(context.Background(), "mch_1", Running); done <- err }()
	select {
	case err := <-done:
		t.Log(err)
	case <-time.After(6 * time.Second):
		t.Error("Until hides a forbidden event stream for ever")
	}
}

// A server where the new machine is still starting: phase stopped, wanted running.
type starting struct {
	machinepb.UnimplementedMachineServer
	pointpb.UnimplementedPointServer
	clusterpb.UnimplementedClusterServer
	log           chan string
	phase, wanted modelpb.Phase
	called        bool
}
type stM struct {
	machinepb.UnimplementedMachineServer
	s *starting
}
type stP struct {
	pointpb.UnimplementedPointServer
	s *starting
}
type stD struct {
	diskpb.UnimplementedDiskServer
	s *starting
}
type stC struct {
	clusterpb.UnimplementedClusterServer
	s *starting
}

func (m stM) placed() *clusterstate.Placed {
	p := &clusterstate.Placed{Id: "mch_1", Phase: m.s.phase, Wanted: m.s.wanted}
	if m.s.called {
		p.CalledOff = &clusterstate.LastCalledOff{Why: "the point has failed"}
	}
	return p
}
func (m stM) Get(context.Context, *machinepb.GetRequest) (*clusterstate.Placed, error) {
	return m.placed(), nil
}
func (m stM) Create(_ context.Context, r *machinepb.CreateRequest) (*clusterstate.Placed, error) {
	m.s.log <- "create"
	return m.placed(), nil
}
func (m stM) Stop(context.Context, *machinepb.StopRequest) (*clusterstate.Wanted, error) {
	m.s.log <- "stop"
	m.s.wanted = modelpb.Phase_PHASE_STOPPED
	return &clusterstate.Wanted{}, nil
}
func (m stM) Remove(context.Context, *machinepb.RemoveRequest) (*machinepb.RemoveAnswer, error) {
	if m.s.wanted != modelpb.Phase_PHASE_STOPPED {
		m.s.log <- "remove-refused"
		return nil, typedDetailError(codes.FailedPrecondition, "the machine cannot do this in the phase it is in", "virtax.machine.WrongPhase")
	}
	m.s.log <- "remove"
	return &machinepb.RemoveAnswer{Left: []string{"dsk_copy"}}, nil
}
func (p stP) Ready(context.Context, *pointpb.ReadyRequest) (*modelpb.Point, error) {
	return &modelpb.Point{Id: "pnt_1", Ready: true, Disks: []*modelpb.PointDisk{{Name: "boot", Disk: "dsk_p"}}}, nil
}
func (d stD) Copy(_ context.Context, r *diskpb.CopyRequest) (*modelpb.Disk, error) {
	d.s.log <- "copy:" + r.GetDescribed().GetName()
	return &modelpb.Disk{Id: "dsk_copy"}, nil
}
func (d stD) Ready(context.Context, *diskpb.ReadyRequest) (*modelpb.Disk, error) {
	return &modelpb.Disk{Id: "dsk_copy", Ready: true}, nil
}
func (d stD) Remove(context.Context, *diskpb.RemoveRequest) (*diskpb.RemoveAnswer, error) {
	d.s.log <- "disk-remove"
	return &diskpb.RemoveAnswer{}, nil
}
func (c stC) Events(_ *clusterpb.EventsRequest, st grpc.ServerStreamingServer[clusterpb.Event]) error {
	st.SendHeader(nil)
	<-st.Context().Done()
	return nil
}
func starter(t *testing.T) (*starting, *Client) {
	s := &starting{log: make(chan string, 50), phase: modelpb.Phase_PHASE_STOPPED, wanted: modelpb.Phase_PHASE_RUNNING}
	return s, serve(t, func(g *grpc.Server) {
		machinepb.RegisterMachineServer(g, stM{s: s})
		pointpb.RegisterPointServer(g, stP{s: s})
		diskpb.RegisterDiskServer(g, stD{s: s})
		clusterpb.RegisterClusterServer(g, stC{s: s})
	})
}
func drain(s *starting) (out []string) {
	for {
		select {
		case x := <-s.log:
			out = append(out, x)
		default:
			return
		}
	}
}
func TestReviewRemoveAllWhileStarting(t *testing.T) {
	s, c := starter(t)
	err := c.Machine.RemoveAll(context.Background(), "mch_1")
	t.Log(drain(s), err)
	if err != nil {
		t.Error("RemoveAll cannot remove a machine that is still starting")
	}
}
func TestReviewForkTimeoutCleansUp(t *testing.T) {
	s, c := starter(t)
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	_, err := c.Machine.Fork(ctx, "pnt_1", ForkSpec{Described: Described{Name: "ada"}})
	t.Log(drain(s), err)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Error("not ctx.Err()")
	}
}
func TestReviewForkCalledOff(t *testing.T) {
	s, c := starter(t)
	s.wanted = modelpb.Phase_PHASE_STOPPED
	s.called = true
	_, err := c.Machine.Fork(context.Background(), "pnt_1", ForkSpec{})
	if codeOf(err) != "called-off" {
		t.Error(err)
	}
}
