package machines

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"
)

var boxdUniqueNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*-[0-9a-f]{8}$`)

type fakeBoxdRunner struct {
	calls  [][]string
	handle func(args []string) ([]byte, error)
}

func (f *fakeBoxdRunner) run(_ context.Context, args ...string) ([]byte, error) {
	cp := append([]string(nil), args...)
	f.calls = append(f.calls, cp)
	if f.handle != nil {
		return f.handle(cp)
	}
	return []byte("ok"), nil
}

func newFakeBoxd(handle func(args []string) ([]byte, error)) (*Boxd, *fakeBoxdRunner) {
	fake := &fakeBoxdRunner{handle: handle}
	return &Boxd{bin: "boxd", lesson: "lesson-ready", run: fake.run}, fake
}

func boxdHasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

func boxdHasPair(args []string, key, value string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == key && args[i+1] == value {
			return true
		}
	}
	return false
}

func TestBoxdImplementsMachines(t *testing.T) {
	t.Parallel()
	var m Machines = NewBoxd()
	if m == nil {
		t.Fatal("NewBoxd() is nil")
	}
	var zero Machines = &Boxd{}
	if zero == nil {
		t.Fatal("zero Boxd is nil")
	}
}

func TestNewBoxdEnvDefaults(t *testing.T) {
	// Not parallel: these use t.Setenv.
	t.Setenv("BOXD_BIN", "")
	t.Setenv("BOXD_LESSON_SNAPSHOT", "")
	if b := NewBoxd(); b.bin != "boxd" || b.lesson != "lesson-ready" || b.run == nil {
		t.Errorf("NewBoxd defaults = bin %q lesson %q run nil %v, want boxd/lesson-ready/non-nil",
			b.bin, b.lesson, b.run == nil)
	}
	t.Setenv("BOXD_BIN", "/tmp/custom-boxd")
	t.Setenv("BOXD_LESSON_SNAPSHOT", "my-lesson")
	if b := NewBoxd(); b.bin != "/tmp/custom-boxd" || b.lesson != "my-lesson" {
		t.Errorf("NewBoxd env = bin %q lesson %q, want /tmp/custom-boxd/my-lesson", b.bin, b.lesson)
	}
}

func TestConnectBoxdMissingBinary(t *testing.T) {
	t.Setenv("BOXD_BIN", "/nonexistent/classfork-no-boxd-binary")
	m, closeFn, err := ConnectBoxd()
	if err == nil {
		t.Fatal("ConnectBoxd with missing binary: err = nil, want error")
	}
	if m != nil || closeFn != nil {
		t.Errorf("ConnectBoxd with missing binary = (%v, %v), want (nil, nil)", m, closeFn != nil)
	}
}

func TestBoxdStartTeacher(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	ref, err := b.StartTeacher(context.Background(), "Ada Lovelace")
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want 1 call", fake.calls)
	}
	args := fake.calls[0]
	if args[0] != "new" {
		t.Errorf("args[0] = %q, want new (args %v)", args[0], args)
	}
	if ref.Machine != args[1] {
		t.Errorf("Ref.Machine = %q, want generated name %q", ref.Machine, args[1])
	}
	if ref.Network != "" {
		t.Errorf("Ref.Network = %q, want empty (boxd has no per-fork network)", ref.Network)
	}
	if !strings.HasPrefix(ref.Machine, "ada-lovelace-") || !boxdUniqueNameRe.MatchString(ref.Machine) {
		t.Errorf("Ref.Machine = %q, want sanitized unique ada-lovelace-<8 hex>", ref.Machine)
	}
	if !boxdHasPair(args, "--from-snapshot", "lesson-ready") {
		t.Errorf("args %v missing --from-snapshot lesson-ready", args)
	}
	if !boxdHasPair(args, "--label", "app=classfork") || !boxdHasPair(args, "--label", "classfork.role=teacher") {
		t.Errorf("args %v missing teacher labels", args)
	}
	if !boxdHasPair(args, "--auto-suspend-timeout", "900") {
		t.Errorf("args %v missing --auto-suspend-timeout 900", args)
	}
	if boxdHasArg(args, "--isolated") {
		t.Errorf("teacher machine must not be isolated, args %v", args)
	}
}

func TestBoxdStartTeacherHostileName(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	ref, err := b.StartTeacher(context.Background(), "../../etc; rm -rf")
	if err != nil {
		t.Fatal(err)
	}
	if !boxdUniqueNameRe.MatchString(ref.Machine) || strings.ContainsAny(ref.Machine, "./; ") {
		t.Errorf("hostile name became %q, want safe [a-z0-9-] unique name", ref.Machine)
	}
	if len(fake.calls) != 1 || fake.calls[0][1] != ref.Machine {
		t.Errorf("calls = %v, ref = %q", fake.calls, ref.Machine)
	}
}

func TestBoxdForkStudent(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	ref, err := b.ForkStudent(context.Background(), PointRef{Point: "live-lesson-abc123"}, "Sam")
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want 1", fake.calls)
	}
	args := fake.calls[0]
	if args[0] != "new" || args[1] != ref.Machine {
		t.Errorf("args = %v, ref = %+v", args, ref)
	}
	if !boxdHasPair(args, "--from-snapshot", "live-lesson-abc123") {
		t.Errorf("args %v missing from-snapshot live point", args)
	}
	if !boxdHasArg(args, "--isolated") {
		t.Errorf("student fork must be isolated, args %v", args)
	}
	if !boxdHasPair(args, "--label", "app=classfork") || !boxdHasPair(args, "--label", "classfork.role=student") {
		t.Errorf("args %v missing student labels", args)
	}
	if !boxdHasPair(args, "--auto-suspend-timeout", "900") {
		t.Errorf("args %v missing auto-suspend 900", args)
	}

	b2, fake2 := newFakeBoxd(nil)
	if _, err := b2.ForkStudent(context.Background(), PointRef{}, "Sam"); err == nil {
		t.Error("ForkStudent with empty point: err = nil, want error")
	}
	if len(fake2.calls) != 0 {
		t.Errorf("empty point made calls %v, want none", fake2.calls)
	}
}

func TestBoxdCaptureLesson(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	point, err := b.CaptureLesson(context.Background(), Ref{Machine: "teacher-1234abcd"})
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want 1", fake.calls)
	}
	args := fake.calls[0]
	want := []string{"snapshots", "save", "teacher-1234abcd"}
	if !equalStrings(args[:3], want) {
		t.Errorf("args = %v, want prefix %v", args, want)
	}
	if !strings.HasPrefix(point.Point, "live-lesson-") || !boxdUniqueNameRe.MatchString(point.Point) {
		t.Errorf("point = %q, want unique live-lesson-<8 hex>", point.Point)
	}
	if point.Point != args[3] {
		t.Errorf("point = %q, want snapshot arg %q", point.Point, args[3])
	}

	b2, fake2 := newFakeBoxd(nil)
	if _, err := b2.CaptureLesson(context.Background(), Ref{}); err == nil {
		t.Error("CaptureLesson with empty teacher: err = nil, want error")
	}
	if len(fake2.calls) != 0 {
		t.Errorf("empty teacher made calls %v, want none", fake2.calls)
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestBoxdResetStudentOrder(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	ref, err := b.ResetStudent(context.Background(), Ref{Machine: "old-machine-1"}, PointRef{Point: "live-lesson-x"}, "Sam")
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 2 {
		t.Fatalf("calls = %v, want new then remove", fake.calls)
	}
	if fake.calls[0][0] != "new" || fake.calls[0][1] != ref.Machine {
		t.Errorf("first call = %v, want new machine %q before removal", fake.calls[0], ref.Machine)
	}
	if !equalStrings(fake.calls[1], []string{"machine", "remove", "-y", "old-machine-1"}) {
		t.Errorf("second call = %v, want removal of old after new", fake.calls[1])
	}
}

func TestBoxdResetStudentForkFailureKeepsOld(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(func(args []string) ([]byte, error) {
		if args[0] == "new" {
			return nil, errors.New("org VM limit reached")
		}
		return []byte("ok"), nil
	})
	ref, err := b.ResetStudent(context.Background(), Ref{Machine: "old-machine-1"}, PointRef{Point: "live-lesson-x"}, "Sam")
	if err == nil {
		t.Fatal("fork failure: err = nil, want error")
	}
	if ref != (Ref{}) {
		t.Errorf("fork failure ref = %+v, want empty", ref)
	}
	if len(fake.calls) != 1 || fake.calls[0][0] != "new" {
		t.Errorf("calls = %v, want only the failed new call (old kept)", fake.calls)
	}
}

func TestBoxdResetStudentRemoveFailureReturnsRefAndError(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(func(args []string) ([]byte, error) {
		if len(args) >= 2 && args[0] == "machine" && args[1] == "remove" {
			return nil, errors.New("remove boom")
		}
		return []byte("ok"), nil
	})
	ref, err := b.ResetStudent(context.Background(), Ref{Machine: "old-machine-1"}, PointRef{Point: "live-lesson-x"}, "Sam")
	if err == nil {
		t.Fatal("remove failure: err = nil, want error alongside valid Ref")
	}
	if ref.Machine == "" || ref.Machine == "old-machine-1" || !boxdUniqueNameRe.MatchString(ref.Machine) {
		t.Errorf("ref = %+v, want valid new machine Ref", ref)
	}
	if len(fake.calls) != 2 {
		t.Errorf("calls = %v, want new then remove attempt", fake.calls)
	}
}

func TestBoxdForkForTeacher(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	ref, err := b.ForkForTeacher(context.Background(), Ref{Machine: "student-1234abcd"}, "Debug Copy")
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want 1", fake.calls)
	}
	args := fake.calls[0]
	wantPrefix := []string{"machine", "fork", "student-1234abcd"}
	if !equalStrings(args[:3], wantPrefix) || args[3] != ref.Machine {
		t.Errorf("args = %v, ref = %+v", args, ref)
	}
	if !boxdHasArg(args, "--isolated") {
		t.Errorf("debug fork must be isolated, args %v", args)
	}
	if !boxdHasPair(args, "--label", "app=classfork") || !boxdHasPair(args, "--label", "classfork.role=debug") {
		t.Errorf("args %v missing debug labels", args)
	}
	if !boxdHasPair(args, "--auto-suspend-timeout", "900") {
		t.Errorf("args %v missing auto-suspend 900", args)
	}
}

func TestBoxdRemoveMachine(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	if err := b.RemoveMachine(context.Background(), Ref{Machine: "cf-x-1234abcd"}); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 || !equalStrings(fake.calls[0], []string{"machine", "remove", "-y", "cf-x-1234abcd"}) {
		t.Errorf("calls = %v, want machine remove -y", fake.calls)
	}

	b2, fake2 := newFakeBoxd(nil)
	if err := b2.RemoveMachine(context.Background(), Ref{}); err != nil {
		t.Fatalf("empty machine: err = %v, want nil", err)
	}
	if len(fake2.calls) != 0 {
		t.Errorf("empty machine made calls %v, want none", fake2.calls)
	}

	b3, _ := newFakeBoxd(func(args []string) ([]byte, error) {
		return nil, errors.New("no machine named cf-gone")
	})
	if err := b3.RemoveMachine(context.Background(), Ref{Machine: "cf-gone"}); err != nil {
		t.Errorf("no machine error: err = %v, want nil (already gone)", err)
	}
}

func TestBoxdRemovePoint(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	err := b.RemovePoint(context.Background(), PointRef{Point: "lesson-ready"})
	if err == nil {
		t.Fatal("removing lesson-ready: err = nil, want refusal")
	}
	if !strings.Contains(err.Error(), "lesson-ready") {
		t.Errorf("refusal = %v, want it to name lesson-ready", err)
	}
	if len(fake.calls) != 0 {
		t.Errorf("lesson-ready removal made calls %v, want none", fake.calls)
	}

	b2, fake2 := newFakeBoxd(nil)
	if err := b2.RemovePoint(context.Background(), PointRef{Point: "live-lesson-1234abcd"}); err != nil {
		t.Fatal(err)
	}
	if len(fake2.calls) != 1 || !equalStrings(fake2.calls[0], []string{"snapshots", "remove", "-y", "live-lesson-1234abcd"}) {
		t.Errorf("calls = %v, want snapshots remove -y", fake2.calls)
	}

	b3, fake3 := newFakeBoxd(nil)
	if err := b3.RemovePoint(context.Background(), PointRef{}); err != nil {
		t.Fatalf("empty point: err = %v, want nil", err)
	}
	if len(fake3.calls) != 0 {
		t.Errorf("empty point made calls %v, want none", fake3.calls)
	}

	for _, msg := range []string{"no snapshot named x", "snapshot not found"} {
		bx, _ := newFakeBoxd(func(args []string) ([]byte, error) {
			return nil, errors.New(msg)
		})
		if err := bx.RemovePoint(context.Background(), PointRef{Point: "live-lesson-gone"}); err != nil {
			t.Errorf("not-found %q: err = %v, want nil", msg, err)
		}
	}
}

func TestBoxdSetInternet(t *testing.T) {
	t.Parallel()
	b, fake := newFakeBoxd(nil)
	if err := b.SetInternet(context.Background(), Ref{Machine: "cf-a"}, true); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 || !equalStrings(fake.calls[0], []string{"machine", "egress", "cf-a", "--clear"}) {
		t.Errorf("on calls = %v, want machine egress cf-a --clear", fake.calls)
	}

	b2, fake2 := newFakeBoxd(nil)
	if err := b2.SetInternet(context.Background(), Ref{Machine: "cf-b"}, false); err != nil {
		t.Fatal(err)
	}
	if len(fake2.calls) != 1 || !equalStrings(fake2.calls[0], []string{"machine", "egress", "cf-b", "none"}) {
		t.Errorf("off calls = %v, want machine egress cf-b none", fake2.calls)
	}
}

func TestBoxdReadMemory(t *testing.T) {
	t.Parallel()
	const listJSON = `[
	 {"name":"cf-teacher-1","status":"running","size":"1x4G","labels":{"app":"classfork","classfork.role":"teacher"},"memory_bytes":4294967296,"vcpu":1},
	 {"name":"good-shore","status":"running","size":"2x8G","labels":{},"memory_bytes":8589934592,"vcpu":2},
	 {"name":"other-machine","status":"running","labels":{"app":"other"},"memory_bytes":17179869184},
	 {"name":"cf-student-2","status":"running","labels":{"app":"classfork","classfork.role":"student"},"vcpu":1}
	]`
	b, fake := newFakeBoxd(func(args []string) ([]byte, error) {
		if !equalStrings(args, []string{"machine", "list", "--json"}) {
			return nil, fmt.Errorf("unexpected args %v", args)
		}
		return []byte(listJSON), nil
	})
	before := time.Now()
	mem, err := b.ReadMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 1 {
		t.Fatalf("calls = %v, want 1", fake.calls)
	}
	if mem.Machines != 2 {
		t.Errorf("Machines = %d, want 2 labelled app=classfork only", mem.Machines)
	}
	wantGiven := uint64(4294967296) + (4 << 30)
	if mem.Given != wantGiven {
		t.Errorf("Given = %d, want %d (reported 4GiB + 4GiB fallback for missing)", mem.Given, wantGiven)
	}
	if mem.Used != 0 || mem.Total != 0 {
		t.Errorf("Used/Total = %d/%d, want 0/0 meaning unknown", mem.Used, mem.Total)
	}
	if mem.At.Before(before) || time.Since(mem.At) > time.Minute {
		t.Errorf("At = %v, want about now", mem.At)
	}
}

func TestBoxdReadMemoryBadJSON(t *testing.T) {
	t.Parallel()
	b, _ := newFakeBoxd(func(args []string) ([]byte, error) { return []byte("not json"), nil })
	if _, err := b.ReadMemory(context.Background()); err == nil {
		t.Error("bad JSON: err = nil, want error")
	}
}

type fakeBoxdProc struct {
	buf     bytes.Buffer
	waits   int
	closes  int
	waitErr error
}

func (p *fakeBoxdProc) Write(data []byte) (int, error) { return p.buf.Write(data) }
func (p *fakeBoxdProc) Wait() error                    { p.waits++; return p.waitErr }
func (p *fakeBoxdProc) Close() error                   { p.closes++; return nil }

func TestBoxdOpenShell(t *testing.T) {
	t.Parallel()
	proc := &fakeBoxdProc{}
	var gotMachine string
	var gotOut io.Writer
	b := &Boxd{
		bin: "boxd", lesson: "lesson-ready",
		starter: func(_ context.Context, machine string, out io.Writer) (shellProc, error) {
			gotMachine = machine
			gotOut = out
			return proc, nil
		},
	}
	var out bytes.Buffer
	sh, err := b.OpenShell(context.Background(), Ref{Machine: "cf-student-1"}, 80, 24, &out)
	if err != nil {
		t.Fatal(err)
	}
	if gotMachine != "cf-student-1" {
		t.Errorf("starter machine = %q, want cf-student-1", gotMachine)
	}
	if gotOut != io.Writer(&out) {
		t.Errorf("starter out = %v, want caller's writer", gotOut)
	}
	if _, err := sh.Write([]byte("ls -la\n")); err != nil {
		t.Fatal(err)
	}
	if proc.buf.String() != "ls -la\n" {
		t.Errorf("proc stdin = %q, want write passed through", proc.buf.String())
	}
	if err := sh.Resize(120, 40); err != nil {
		t.Errorf("Resize = %v, want nil no-op", err)
	}
	if err := sh.Wait(); err != nil {
		t.Fatalf("Wait = %v", err)
	}
	if err := sh.Wait(); err != nil {
		t.Fatalf("second Wait = %v, want nil (idempotent)", err)
	}
	if proc.waits != 1 {
		t.Errorf("proc waits = %d, want 1 (Wait idempotent)", proc.waits)
	}
	if err := sh.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	if err := sh.Close(); err != nil {
		t.Fatalf("second Close = %v, want nil", err)
	}
	if proc.closes != 1 {
		t.Errorf("proc closes = %d, want 1", proc.closes)
	}

	b2 := &Boxd{starter: func(_ context.Context, machine string, out io.Writer) (shellProc, error) {
		t.Error("starter must not run for empty machine")
		return proc, nil
	}}
	if _, err := b2.OpenShell(context.Background(), Ref{}, 80, 24, &out); err == nil {
		t.Error("empty machine: err = nil, want error")
	}
}

func TestSanitizeBoxdName(t *testing.T) {
	t.Parallel()
	tests := []struct{ in, want string }{
		{"../../etc; rm -rf", "etc-rm-rf"},
		{"Ada Lovelace!", "ada-lovelace"},
		{"", ""},
		{"!!!", ""},
		{"  --Hello__World--  ", "hello-world"},
		{"UPPER123", "upper123"},
		{"a---b", "a-b"},
		{"student-01", "student-01"},
		{"café", "caf"},
	}
	for _, tt := range tests {
		if got := sanitizeBoxdName(tt.in); got != tt.want {
			t.Errorf("sanitizeBoxdName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestUniqueBoxdName(t *testing.T) {
	t.Parallel()
	tests := []struct {
		input, fallback, prefix string
	}{
		{"Ada Lovelace!", "cf-machine", "ada-lovelace-"},
		{"../../etc; rm -rf", "cf-machine", "etc-rm-rf-"},
		{"", "cf-machine", "cf-machine-"},
		{"!!!", "live-lesson", "live-lesson-"},
	}
	for _, tt := range tests {
		got := uniqueBoxdName(tt.input, tt.fallback)
		if !strings.HasPrefix(got, tt.prefix) || !boxdUniqueNameRe.MatchString(got) {
			t.Errorf("uniqueBoxdName(%q, %q) = %q, want prefix %q + 8 hex", tt.input, tt.fallback, got, tt.prefix)
		}
	}

	long := uniqueBoxdName(strings.Repeat("a", 100), "cf-machine")
	if len(long) > 32+1+8 {
		t.Errorf("long name = %q (len %d), want truncated to at most %d", long, len(long), 32+1+8)
	}
	if !boxdUniqueNameRe.MatchString(long) {
		t.Errorf("long name = %q, want safe unique shape", long)
	}

	if a, b := uniqueBoxdName("Sam", "cf-machine"), uniqueBoxdName("Sam", "cf-machine"); a == b {
		t.Errorf("two unique names for same input collide: %q", a)
	}
}
