package machines

import (
	"context"
	"io"
	"time"
)

type Ref struct{ Machine, Network string } // virtax ids, never sent to a browser
type PointRef struct{ Point string }

type Memory struct {
	At                 time.Time
	Machines           int
	Given, Used, Total uint64 // bytes
}

type Shell interface {
	io.Writer
	Resize(cols, rows uint32) error
	Wait() error  // until the shell ends
	Close() error // lets go of it, the shell runs on
}

type Machines interface {
	StartTeacher(ctx context.Context, name string) (Ref, error) // from the lesson template
	CaptureLesson(ctx context.Context, teacher Ref) (PointRef, error)
	ForkStudent(ctx context.Context, from PointRef, name string) (Ref, error)
	ResetStudent(ctx context.Context, old Ref, from PointRef, name string) (Ref, error)
	ForkForTeacher(ctx context.Context, student Ref, name string) (Ref, error) // "I'm stuck"
	RemoveMachine(ctx context.Context, ref Ref) error
	RemovePoint(ctx context.Context, ref PointRef) error
	// ctx lives as long as the shell, so never pass a request's context.
	OpenShell(ctx context.Context, ref Ref, cols, rows uint32, out io.Writer) (Shell, error)
	SetInternet(ctx context.Context, ref Ref, on bool) error // exam mode
	ReadMemory(ctx context.Context) (Memory, error)
}
