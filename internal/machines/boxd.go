package machines

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Boxd adapts the boxd CLI (hosted virtax) to Machines. Facts that shape it:
//
//   - boxd names are global to the org/region and collide, so every machine
//     and lesson snapshot gets a unique generated name. A reset makes the new
//     machine before removing the old under the same logical name, so the
//     generated name must not reuse the old one.
//   - boxd has no per-fork network object. Isolation is a creation flag
//     (--isolated), so Ref.Network is always "" and nothing is lost by that:
//     there is no network id to clean up or hand back.
//   - the CLI exposes machine memory_bytes but no host used/total figure, so
//     ReadMemory reports Used and Total as 0 meaning unknown, not zero.
type Boxd struct {
	bin    string
	lesson string

	// run executes the boxd CLI with an argument array. Tests replace it.
	run func(ctx context.Context, args ...string) ([]byte, error)
	// starter starts a shell over the CLI. Tests replace it.
	starter func(ctx context.Context, machine string, out io.Writer) (shellProc, error)
}

var _ Machines = (*Boxd)(nil)

func NewBoxd() *Boxd {
	bin := os.Getenv("BOXD_BIN")
	if bin == "" {
		bin = "boxd"
	}
	lesson := os.Getenv("BOXD_LESSON_SNAPSHOT")
	if lesson == "" {
		lesson = lessonPoint
	}
	b := &Boxd{bin: bin, lesson: lesson}
	b.run = defaultRunner(bin)
	return b
}

// ConnectBoxd is for future cmd/api wiring by its owner: it checks the CLI
// exists and hands back a Boxd. There is no client to close.
func ConnectBoxd() (Machines, func(), error) {
	b := NewBoxd()
	if _, err := exec.LookPath(b.binary()); err != nil {
		return nil, nil, fmt.Errorf("find boxd CLI %q: %w", b.binary(), err)
	}
	return b, func() {}, nil
}

func (b *Boxd) binary() string {
	if b != nil && b.bin != "" {
		return b.bin
	}
	if bin := os.Getenv("BOXD_BIN"); bin != "" {
		return bin
	}
	return "boxd"
}

func (b *Boxd) lessonSnapshot() string {
	if b != nil && b.lesson != "" {
		return b.lesson
	}
	if lesson := os.Getenv("BOXD_LESSON_SNAPSHOT"); lesson != "" {
		return lesson
	}
	return lessonPoint
}

func defaultRunner(bin string) func(ctx context.Context, args ...string) ([]byte, error) {
	return func(ctx context.Context, args ...string) ([]byte, error) {
		out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
		if err != nil {
			trimmed := strings.TrimSpace(string(out))
			if trimmed != "" {
				return out, fmt.Errorf("boxd %s: %w: %s", strings.Join(args, " "), err, trimmed)
			}
			return out, fmt.Errorf("boxd %s: %w", strings.Join(args, " "), err)
		}
		return out, nil
	}
}

func (b *Boxd) call(ctx context.Context, args ...string) ([]byte, error) {
	if b.run != nil {
		return b.run(ctx, args...)
	}
	return defaultRunner(b.binary())(ctx, args...)
}

// sanitizeBoxdName keeps only [a-z0-9-]. Anything else becomes a hyphen
// separator, repeated hyphens collapse, and edges are trimmed. Student and
// teacher names are hostile input: they only ever reach the CLI as this
// sanitized argument, never inside a shell string.
func sanitizeBoxdName(s string) string {
	var out strings.Builder
	lastHyphen := true // trim leading separators as well as collapsing them
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r += 'a' - 'A'
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			out.WriteRune(r)
			lastHyphen = false
		} else if !lastHyphen {
			out.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.TrimRight(out.String(), "-")
}

const maxBoxdBaseLen = 32

// uniqueBoxdName appends 8 hex chars from crypto/rand so a reset's new
// machine never collides with the old one it replaces.
func uniqueBoxdName(input, fallback string) string {
	base := sanitizeBoxdName(input)
	if base == "" {
		base = sanitizeBoxdName(fallback)
	}
	if base == "" {
		base = "cf-machine"
	}
	if len(base) > maxBoxdBaseLen {
		base = strings.TrimRight(base[:maxBoxdBaseLen], "-")
		if base == "" {
			base = "cf-machine"
		}
	}
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		// crypto/rand failing is vanishingly rare; a time-based suffix
		// keeps naming total without inventing a stored counter.
		return fmt.Sprintf("%s-%08x", base, uint32(time.Now().UnixNano()))
	}
	return base + "-" + hex.EncodeToString(rnd[:])
}

func containsAnyFold(s string, subs ...string) bool {
	lower := strings.ToLower(s)
	for _, sub := range subs {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}

func (b *Boxd) StartTeacher(ctx context.Context, name string) (Ref, error) {
	machine := uniqueBoxdName(name, "cf-machine")
	// Not isolated: the teacher machine is the one being set up, and
	// isolation on boxd is one-way (it can only be added, never removed).
	_, err := b.call(ctx, "new", machine,
		"--from-snapshot", b.lessonSnapshot(),
		"--label", "app=classfork",
		"--label", "classfork.role=teacher",
		"--auto-suspend-timeout", "900")
	if err != nil {
		return Ref{}, err
	}
	// Network stays empty: boxd isolation is a creation flag (--isolated
	// on forks), not a network object a fork owns.
	return Ref{Machine: machine}, nil
}

func (b *Boxd) CaptureLesson(ctx context.Context, teacher Ref) (PointRef, error) {
	if teacher.Machine == "" {
		return PointRef{}, errors.New("boxd: teacher machine is empty")
	}
	snapshot := uniqueBoxdName("", "live-lesson")
	// snapshots save captures memory+disk, so a fork from it resumes what
	// the teacher was running.
	if _, err := b.call(ctx, "snapshots", "save", teacher.Machine, snapshot); err != nil {
		return PointRef{}, err
	}
	return PointRef{Point: snapshot}, nil
}

func (b *Boxd) ForkStudent(ctx context.Context, from PointRef, name string) (Ref, error) {
	if from.Point == "" {
		return Ref{}, errors.New("boxd: lesson point is empty")
	}
	machine := uniqueBoxdName(name, "cf-machine")
	_, err := b.call(ctx, "new", machine,
		"--from-snapshot", from.Point,
		"--isolated",
		"--label", "app=classfork",
		"--label", "classfork.role=student",
		"--auto-suspend-timeout", "900")
	if err != nil {
		return Ref{}, err
	}
	return Ref{Machine: machine}, nil
}

// ResetStudent makes the new machine first, so a failed reset never leaves a
// student with nothing. When only removing the old one fails, the new Ref is
// valid and the error says what was left: check the Ref before the error.
// This is the same semantics as the virtax ResetStudent.
func (b *Boxd) ResetStudent(ctx context.Context, old Ref, from PointRef, name string) (Ref, error) {
	next, err := b.ForkStudent(ctx, from, name)
	if err != nil {
		return Ref{}, err
	}
	return next, b.RemoveMachine(ctx, old)
}

func (b *Boxd) ForkForTeacher(ctx context.Context, student Ref, name string) (Ref, error) {
	if student.Machine == "" {
		return Ref{}, errors.New("boxd: student machine is empty")
	}
	machine := uniqueBoxdName(name, "cf-machine")
	_, err := b.call(ctx, "machine", "fork", student.Machine, machine,
		"--isolated",
		"--label", "app=classfork",
		"--label", "classfork.role=debug",
		"--auto-suspend-timeout", "900")
	if err != nil {
		return Ref{}, err
	}
	return Ref{Machine: machine}, nil
}

func (b *Boxd) RemoveMachine(ctx context.Context, ref Ref) error {
	if ref.Machine == "" {
		return nil
	}
	_, err := b.call(ctx, "machine", "remove", "-y", ref.Machine)
	if err != nil && containsAnyFold(err.Error(), "no machine") {
		// Already gone: cleanup must be idempotent.
		return nil
	}
	return err
}

func (b *Boxd) RemovePoint(ctx context.Context, ref PointRef) error {
	if ref.Point == "" {
		return nil
	}
	// The lesson template snapshot must survive every cleanup, so refuse
	// here rather than trusting every caller to remember.
	if ref.Point == lessonPoint || ref.Point == b.lessonSnapshot() {
		return fmt.Errorf("boxd: refusing to remove lesson snapshot %q", ref.Point)
	}
	_, err := b.call(ctx, "snapshots", "remove", "-y", ref.Point)
	if err != nil && containsAnyFold(err.Error(), "no snapshot", "not found") {
		return nil
	}
	return err
}

// SetInternet differs honestly from virtax: boxd --clear is unrestricted,
// with no private-network or email deny list like virtax's internetOn.
// Off maps to egress none, which reaches nothing.
func (b *Boxd) SetInternet(ctx context.Context, ref Ref, on bool) error {
	if ref.Machine == "" {
		return errors.New("boxd: machine is empty")
	}
	if on {
		_, err := b.call(ctx, "machine", "egress", ref.Machine, "--clear")
		return err
	}
	_, err := b.call(ctx, "machine", "egress", ref.Machine, "none")
	return err
}

type boxdMachineEntry struct {
	Name        string            `json:"name"`
	Labels      map[string]string `json:"labels"`
	MemoryBytes uint64            `json:"memory_bytes"`
}

func (b *Boxd) ReadMemory(ctx context.Context) (Memory, error) {
	out, err := b.call(ctx, "machine", "list", "--json")
	if err != nil {
		return Memory{}, err
	}
	var entries []boxdMachineEntry
	if err := json.Unmarshal(out, &entries); err != nil {
		return Memory{}, fmt.Errorf("boxd machine list --json: %w", err)
	}
	memory := Memory{At: time.Now()}
	for _, entry := range entries {
		if entry.Labels["app"] != "classfork" {
			continue
		}
		memory.Machines++
		if entry.MemoryBytes > 0 {
			memory.Given += entry.MemoryBytes
		} else {
			// The CLI reported no size; a classfork machine is 1x4G,
			// so 4GiB is the honest fallback rather than 0.
			memory.Given += 4 << 30
		}
	}
	// Used and Total stay 0 meaning unknown: boxd CLI exposes no host
	// used/total or shared-memory figure, and 0 must not be read as
	// zero usage.
	return memory, nil
}

// shellProc is the local CLI client behind a boxd shell.
type shellProc interface {
	io.Writer
	Wait() error
	Close() error
}

type boxdShell struct {
	proc shellProc

	waitOnce  sync.Once
	waitErr   error
	closeOnce sync.Once
	closeErr  error
}

func (s *boxdShell) Write(p []byte) (int, error) { return s.proc.Write(p) }

// Resize is a documented no-op: the boxd CLI has no resize call, so the PTY
// size is whatever boxd allocates.
func (s *boxdShell) Resize(cols, rows uint32) error { return nil }

func (s *boxdShell) Wait() error {
	s.waitOnce.Do(func() { s.waitErr = s.proc.Wait() })
	return s.waitErr
}

func (s *boxdShell) Close() error {
	s.closeOnce.Do(func() { s.closeErr = s.proc.Close() })
	return s.closeErr
}

// execShellProc is the real starter's process: stdin feeds the shell, and
// stdout+stderr go to the caller's writer.
type execShellProc struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser

	waitOnce  sync.Once
	waitErr   error
	closeOnce sync.Once
	closeErr  error
}

func (p *execShellProc) Write(data []byte) (int, error) {
	if p.stdin == nil {
		return 0, errors.New("boxd shell: stdin is closed")
	}
	return p.stdin.Write(data)
}

func (p *execShellProc) Wait() error {
	p.waitOnce.Do(func() {
		if p.cmd != nil {
			p.waitErr = p.cmd.Wait()
		}
	})
	return p.waitErr
}

// Close closes stdin and ends the local CLI client. Unlike virtax
// keep-shells, the remote shell may end when the client ends: a known
// limit to verify live.
func (p *execShellProc) Close() error {
	p.closeOnce.Do(func() {
		if p.stdin != nil {
			p.closeErr = p.stdin.Close()
		}
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		_ = p.Wait() // reap the client we just ended
	})
	return p.closeErr
}

func (b *Boxd) defaultStarter(ctx context.Context, machine string, out io.Writer) (shellProc, error) {
	cmd := exec.CommandContext(ctx, b.binary(), "machine", "exec", "--tty", machine, "--", "bash", "-l")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = out
	cmd.Stderr = out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &execShellProc{cmd: cmd, stdin: stdin}, nil
}

func (b *Boxd) OpenShell(ctx context.Context, ref Ref, cols, rows uint32, out io.Writer) (Shell, error) {
	if ref.Machine == "" {
		return nil, errors.New("boxd: machine is empty")
	}
	if out == nil {
		out = io.Discard
	}
	// cols and rows are unused: boxd CLI has no resize call (see Resize).
	start := b.starter
	if start == nil {
		start = b.defaultStarter
	}
	proc, err := start(ctx, ref.Machine, out)
	if err != nil {
		return nil, err
	}
	if proc == nil {
		return nil, errors.New("boxd: shell starter returned no process")
	}
	return &boxdShell{proc: proc}, nil
}
