package virtax

import (
	"bytes"
	"context"
	"io"
	"sync"

	insidepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/inside"
)

// Process is a command running inside a machine. One goroutine reads its
// output and records how it ended; it ends when the command does, also when
// Wait is never called. Write, Resize and CloseInput are safe to call from
// many goroutines.
type Process struct {
	op     string
	ctx    context.Context
	cancel context.CancelFunc
	send   func(*insidepb.Typed) error

	mu     sync.Mutex
	closed bool

	done chan struct{}
	exit Exit
	err  error
}

func (p *Process) read(recv func() (*insidepb.Written, error), stdout, stderr io.Writer) {
	// Cancelling here lets go of the stream as soon as the command ends,
	// so nothing depends on the caller calling Close.
	defer p.cancel()
	defer close(p.done)
	for {
		written, err := recv()
		if err != nil {
			if p.ctx.Err() != nil {
				p.err = ctxError(p.op, p.ctx)
				return
			}
			if err == io.EOF {
				// The stream ended without saying how the command ended,
				// so this must not read as a command that succeeded.
				p.err = &Error{
					Class: ClassUnavailable, Code: "connection-lost", Op: p.op,
					Message: "the stream ended without saying how the command ended",
				}
				return
			}
			p.err = failure(p.op, err)
			return
		}
		switch body := written.GetWritten().(type) {
		case *insidepb.Written_Output:
			if stdout != nil {
				_, _ = stdout.Write(body.Output)
			}
		case *insidepb.Written_Errors:
			if stderr != nil {
				_, _ = stderr.Write(body.Errors)
			}
		case *insidepb.Written_Exited:
			if signal := body.Exited.GetSignal(); signal != "" {
				p.exit = Exit{Signal: signal}
			} else {
				p.exit = Exit{Code: int(body.Exited.GetCode())}
			}
			return
		case *insidepb.Written_Taken:
			p.exit = Exit{Taken: true}
			return
		}
	}
}

func checkCommand(op string, id MachineID, cmd Command) error {
	if err := needID(op, "machine", string(id)); err != nil {
		return err
	}
	if len(cmd.Args) == 0 || cmd.Args[0] == "" {
		return invalid(op, "not-given", "no command given")
	}
	if cmd.Terminal != nil && (cmd.Terminal.Columns == 0 || cmd.Terminal.Rows == 0) {
		return invalid(op, "not-a-size", "a terminal needs columns and rows, both above zero")
	}
	return nil
}

// startFailure reads a stream whose start message could not be sent, to
// get the real error virtax ended it with.
func startFailure(op string, ctx context.Context, recv func() error) error {
	for {
		err := recv()
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return ctxError(op, ctx)
		}
		if err == io.EOF {
			return &Error{
				Class: ClassUnavailable, Code: "connection-lost", Op: op,
				Message: "the stream ended without saying why",
			}
		}
		return failure(op, err)
	}
}

// Exec opens the Inside.Exec stream, sends the start message first, and
// answers the running command. The ctx given here lives as long as the
// process, as with exec.CommandContext: cancelling it ends the stream, so
// a web handler must not pass its request context for a kept shell.
func (i *InsideService) Exec(ctx context.Context, id MachineID, cmd Command) (*Process, error) {
	op := "Inside.Exec"
	if err := checkCommand(op, id, cmd); err != nil {
		return nil, err
	}
	exec := &insidepb.Exec{Command: cmd.Args, Env: cmd.Env}
	if cmd.Dir != "" {
		exec.Cwd = &cmd.Dir
	}
	if cmd.User != "" {
		exec.User = &cmd.User
	}
	if cmd.Terminal != nil {
		exec.Terminal = &insidepb.Terminal{Columns: cmd.Terminal.Columns, Rows: cmd.Terminal.Rows}
	}
	if cmd.Keep != "" {
		keep := true
		exec.As = &cmd.Keep
		exec.Keep = &keep
	}
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := i.client.insides().Exec(i.client.withKey(streamCtx))
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return nil, ctxError(op, ctx)
		}
		return nil, failure(op, err)
	}
	if err := stream.Send(&insidepb.ExecRequest{Request: &insidepb.ExecRequest_Start{
		Start: &insidepb.ExecStart{Machine: string(id), Exec: exec},
	}}); err != nil {
		if err == io.EOF {
			// Send says only that the stream is over; the real error is
			// on the stream, so read it before giving up.
			err = startFailure(op, ctx, func() error { _, err := stream.Recv(); return err })
			cancel()
			return nil, err
		}
		cancel()
		if ctx.Err() != nil {
			return nil, ctxError(op, ctx)
		}
		return nil, failure(op, err)
	}
	process := &Process{op: op, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	process.send = func(typed *insidepb.Typed) error {
		return stream.Send(&insidepb.ExecRequest{Request: &insidepb.ExecRequest_Typed{Typed: typed}})
	}
	go process.read(stream.Recv, cmd.Stdout, cmd.Stderr)
	return process, nil
}

// Join joins a kept command by name and answers it. The ctx given here
// lives as long as the process, as with exec.CommandContext. Joining a
// command that is not there can appear to succeed and fail only on the
// first read, with no-such-exec; Attach handles that.
func (i *InsideService) Join(ctx context.Context, id MachineID, name string, stdout, stderr io.Writer) (*Process, error) {
	op := "Inside.Join"
	if err := needID(op, "machine", string(id)); err != nil {
		return nil, err
	}
	if name == "" {
		return nil, invalid(op, "not-given", "no command name given")
	}
	streamCtx, cancel := context.WithCancel(ctx)
	stream, err := i.client.insides().Join(i.client.withKey(streamCtx))
	if err != nil {
		cancel()
		if ctx.Err() != nil {
			return nil, ctxError(op, ctx)
		}
		return nil, failure(op, err)
	}
	if err := stream.Send(&insidepb.JoinRequest{Request: &insidepb.JoinRequest_Start{
		Start: &insidepb.JoinStart{Machine: string(id), Exec: name},
	}}); err != nil {
		if err == io.EOF {
			err = startFailure(op, ctx, func() error { _, err := stream.Recv(); return err })
			cancel()
			return nil, err
		}
		cancel()
		if ctx.Err() != nil {
			return nil, ctxError(op, ctx)
		}
		return nil, failure(op, err)
	}
	process := &Process{op: op, ctx: ctx, cancel: cancel, done: make(chan struct{})}
	process.send = func(typed *insidepb.Typed) error {
		return stream.Send(&insidepb.JoinRequest{Request: &insidepb.JoinRequest_Typed{Typed: typed}})
	}
	go process.read(stream.Recv, stdout, stderr)
	return process, nil
}

// Run is Exec, then Wait, with the output collected. It closes the
// command's input at once. An exit code other than 0 is a result, not an
// error.
func (i *InsideService) Run(ctx context.Context, id MachineID, cmd Command) (*Result, error) {
	var stdout, stderr lockedBuffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	process, err := i.Exec(ctx, id, cmd)
	if err != nil {
		return nil, err
	}
	_ = process.CloseInput()
	exit, err := process.Wait()
	if err != nil {
		return nil, err
	}
	return &Result{Exit: exit, Stdout: stdout.bytes(), Stderr: stderr.bytes()}, nil
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.buf.Bytes()...)
}

// Write sends input to the command, split into pieces of at most 1 MiB.
// Writing to a command that has ended is class conflict, code
// already-ended.
func (p *Process) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.endedError(); err != nil {
		return 0, err
	}
	written := 0
	for len(b) > 0 {
		piece := b
		if len(piece) > 1<<20 {
			piece = piece[:1<<20]
		}
		if err := p.send(&insidepb.Typed{Typed: &insidepb.Typed_Bytes{Bytes: piece}}); err != nil {
			return written, p.sendError(err)
		}
		written += len(piece)
		b = b[len(piece):]
	}
	return written, nil
}

// CloseInput ends the command's input. Calling it again does nothing.
// Closing the input of a command that has ended is class conflict, code
// already-ended.
func (p *Process) CloseInput() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	if err := p.endedError(); err != nil {
		return err
	}
	p.closed = true
	end := true
	if err := p.send(&insidepb.Typed{Typed: &insidepb.Typed_End{End: end}}); err != nil {
		return p.sendError(err)
	}
	return nil
}

// Resize tells the command's terminal its new size. Resizing a command
// that has ended is class conflict, code already-ended.
func (p *Process) Resize(size Size) error {
	if size.Columns == 0 || size.Rows == 0 {
		return invalid(p.op, "not-a-size", "a terminal needs columns and rows, both above zero")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.endedError(); err != nil {
		return err
	}
	err := p.send(&insidepb.Typed{Typed: &insidepb.Typed_Resize{Resize: &insidepb.Resize{
		Columns: size.Columns, Rows: size.Rows,
	}}})
	if err != nil {
		return p.sendError(err)
	}
	return nil
}

// endedError is already-ended when the command has ended, and nil while
// it may still take input. A ctx that ended wins, as in Wait.
func (p *Process) endedError() error {
	if p.ctx.Err() != nil {
		return ctxError(p.op, p.ctx)
	}
	select {
	case <-p.done:
		return &Error{
			Class: ClassConflict, Code: "already-ended", Op: p.op,
			Message: "the command has already ended",
		}
	default:
		return nil
	}
}

// sendError turns a failed Send into the caller's error. grpc returns
// io.EOF from Send when the stream is over, which here means the command
// has ended, not that the API is unreachable.
func (p *Process) sendError(err error) error {
	if p.ctx.Err() != nil {
		return ctxError(p.op, p.ctx)
	}
	if err == io.EOF {
		return &Error{
			Class: ClassConflict, Code: "already-ended", Op: p.op,
			Message: "the command has already ended",
		}
	}
	if ended := p.endedError(); ended != nil {
		return ended
	}
	return failure(p.op, err)
}

// Wait waits for the command to end and answers how it ended. It is safe
// to call more than once. When the command ended because its ctx ended,
// the error is the ctx's own, so errors.Is(err, ctx.Err()) is true. A stream that ends without saying how the
// command ended is an unavailable error with code connection-lost, never
// a success.
func (p *Process) Wait() (Exit, error) {
	<-p.done
	return p.exit, p.err
}

// Close lets go of the command by cancelling our stream only. A kept
// command keeps running; an ordinary one is ended by virtax.
func (p *Process) Close() error {
	p.cancel()
	return nil
}
