package virtax

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

// Test 11: every error class, the renamed codes, errors.Is and errors.As.
func TestErrorClasses(t *testing.T) {
	cases := []struct {
		code  codes.Code
		class Class
		is    error
	}{
		{codes.InvalidArgument, ClassInvalid, ErrInvalid},
		{codes.NotFound, ClassMissing, ErrMissing},
		{codes.FailedPrecondition, ClassConflict, ErrConflict},
		{codes.ResourceExhausted, ClassExhausted, ErrExhausted},
		{codes.PermissionDenied, ClassForbidden, ErrForbidden},
		{codes.Unavailable, ClassUnavailable, ErrUnavailable},
		{codes.Internal, ClassUnavailable, ErrUnavailable},
	}
	for _, tc := range cases {
		err := failure("Machine.Get", status.Error(tc.code, "words"))
		var own *Error
		if !errors.As(err, &own) || own.Class != tc.class || !errors.Is(err, tc.is) {
			t.Fatalf("%v: %+v", tc.code, err)
		}
	}
	renamed := map[string]string{
		"DiskHeld": "disk-held-by-point", "Mismatch": "devices-do-not-line-up",
		"NotDrained": "node-not-drained", "NoInit": "no-init-inside",
		"NotWorker": "not-a-worker", "Unneeded": "unneeded-certificate",
	}
	for name, want := range renamed {
		err := failure("Op", typedDetailError(codes.FailedPrecondition, "x", "virtax.machine."+name))
		if codeOf(err) != want {
			t.Fatalf("%s: got %q want %q", name, codeOf(err), want)
		}
	}
	err := failure("Machine.Get", detailError(codes.NotFound, "gone", &modelpb.NoSuchMachine{Machine: "mch_1"}))
	var own *Error
	if !errors.As(err, &own) || own.Code != "no-such-machine" || own.Fields["machine"] != "mch_1" {
		t.Fatalf("fields: %+v", own)
	}
	if codeOf(failure("Op", status.Error(codes.Unavailable, "down"))) != "api-unreachable" {
		t.Fatal("unavailable without detail")
	}
}

// The fake's known answers, from the prompt's table.
func TestKnownFakeAnswers(t *testing.T) {
	client := startRealFake(t)
	ctx := context.Background()
	if _, err := client.Machine.Get(ctx, "mch_0000000000000000"); codeOf(err) != "no-such-machine" {
		t.Fatalf("unknown machine: %v", err)
	}
}
