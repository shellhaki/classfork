package api

import (
	"bytes"
	"context"
	crand "crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/shellhaki/classfork/internal/machines"
)

type Fake struct {
	Fails float64
	mu    sync.Mutex

	alive  map[string]bool
	shells map[string][]context.CancelFunc
}

var _ machines.Machines = (*Fake)(nil)

func NewFake(fails float64) *Fake {
	return &Fake{Fails: fails, alive: map[string]bool{}, shells: map[string][]context.CancelFunc{}}
}
func (f *Fake) make(ctx context.Context) (machines.Ref, error) {
	select {
	case <-time.After(time.Duration(300+rand.IntN(900)) * time.Millisecond):
	case <-ctx.Done():
		return machines.Ref{}, ctx.Err()
	}
	if rand.Float64() < f.Fails {
		return machines.Ref{}, errors.New("fake failure")
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	id := "fake-" + crand.Text()
	f.alive[id] = true
	return machines.Ref{Machine: id, Network: "net-" + id}, nil
}

func (f *Fake) StartTeacher(ctx context.Context, _ string) (machines.Ref, error) { return f.make(ctx) }
func (f *Fake) CaptureLesson(ctx context.Context, _ machines.Ref) (machines.PointRef, error) {
	select {
	case <-ctx.Done():
		return machines.PointRef{}, ctx.Err()
	case <-time.After(400 * time.Millisecond):
		return machines.PointRef{Point: "fake-" + crand.Text()}, nil
	}
}

func (f *Fake) ForkStudent(ctx context.Context, _ machines.PointRef, _ string) (machines.Ref, error) {
	return f.make(ctx)
}

func (f *Fake) ResetStudent(ctx context.Context, old machines.Ref, _ machines.PointRef, _ string) (machines.Ref, error) {
	next, err := f.make(ctx)
	if err != nil {
		return machines.Ref{}, err
	}
	return next, f.RemoveMachine(ctx, old)
}

func (f *Fake) ForkForTeacher(ctx context.Context, _ machines.Ref, _ string) (machines.Ref, error) {
	return f.make(ctx)
}

// Removing a machine ends its shells first, and its disks and network take a
// little longer, as on virtax.
func (f *Fake) RemoveMachine(_ context.Context, ref machines.Ref) error {
	f.mu.Lock()
	delete(f.alive, ref.Machine)
	for _, stop := range f.shells[ref.Machine] {
		stop()
	}
	delete(f.shells, ref.Machine)
	f.mu.Unlock()
	time.Sleep(50 * time.Millisecond)
	return nil
}

func (f *Fake) RemovePoint(context.Context, machines.PointRef) error  { return nil }
func (f *Fake) SetInternet(context.Context, machines.Ref, bool) error { return nil }
func (f *Fake) ReadMemory(context.Context) (machines.Memory, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := uint64(len(f.alive))
	return machines.Memory{At: time.Now(), Machines: len(f.alive),
		Given: n << 30, Used: 2<<30 + n*80<<20, Total: 32 << 30}, nil
}

func (f *Fake) OpenShell(ctx context.Context, ref machines.Ref, _, _ uint32, out io.Writer) (machines.Shell, error) {
	fmt.Fprint(out, "Fake terminal\r\n$ ")
	ctx, stop := context.WithCancel(ctx)
	f.mu.Lock()
	f.shells[ref.Machine] = append(f.shells[ref.Machine], stop)
	f.mu.Unlock()
	return &fakeShell{ctx, stop, out}, nil
}

type fakeShell struct {
	ctx  context.Context
	stop context.CancelFunc
	out  io.Writer
}

func (s *fakeShell) Write(p []byte) (int, error) {
	if _, err := s.out.Write(bytes.ReplaceAll(p, []byte("\r"), []byte("\r\n$ "))); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *fakeShell) Resize(uint32, uint32) error { return nil }
func (s *fakeShell) Wait() error                 { <-s.ctx.Done(); return nil }
func (s *fakeShell) Close() error                { s.stop(); return nil }
