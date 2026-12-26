package virtax

import (
	"context"
	"errors"
	"time"

	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
)

// Until waits for the machine to reach a phase, and asks nothing of it. It
// follows Cluster.Events for that machine: it opens the stream, waits for
// its headers, then reads the machine once with Machine.Get, and again
// after each event, so no change can be missed.
//
// An error that trying again cannot fix, such as forbidden or invalid,
// is returned at once. An unavailable event stream or Machine.Get is
// tried again after a short pause that grows, for at most 10 seconds in
// a row without success, and then the last error is returned; any event
// or answer that arrives resets that time and the pause.
//
// A machine_called_off event, or a machine whose wanted phase is no longer
// the one waited for and that has been called off, ends the wait with class
// conflict and code called-off. A machine removed meanwhile ends it with
// no-such-machine. The wait ends when ctx ends, with an error for which
// errors.Is(err, ctx.Err()) is true.
func (m *MachineService) Until(ctx context.Context, id MachineID, want Phase) (*Machine, error) {
	op := "Machine.Until"
	if err := needID(op, "machine", string(id)); err != nil {
		return nil, err
	}
	switch want {
	case Stopped, Running, Paused, Hibernated:
	default:
		return nil, invalid(op, "not-a-phase", "%q is not a phase", want)
	}
	pause := 200 * time.Millisecond
	var outageStart time.Time
	for {
		machine, done, progress, err := m.untilOnce(ctx, id, want)
		if done || !retryableStream(err) {
			return machine, err
		}
		if progress {
			outageStart = time.Time{}
			pause = 200 * time.Millisecond
		}
		if outageStart.IsZero() {
			outageStart = time.Now()
		}
		remaining := 10*time.Second - time.Since(outageStart)
		if remaining <= 0 {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctxError(op, ctx)
		case <-time.After(min(pause, remaining)):
		}
		if time.Since(outageStart) >= 10*time.Second {
			return nil, err
		}
		pause = min(pause*2, 2*time.Second)
	}
}

// untilOnce follows one event stream. done is false only when the stream
// failed as unavailable and the wait should open another; progress says
// whether an event or an answer arrived on this stream, which resets the
// outage time and the pause.
func (m *MachineService) untilOnce(ctx context.Context, id MachineID, want Phase) (machine *Machine, done, progress bool, err error) {
	op := "Machine.Until"
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	follow, machineID := true, string(id)
	stream, err := m.client.clusters().Events(m.client.withKey(streamCtx), &clusterpb.EventsRequest{
		Follow: &follow, Machine: &machineID,
	})
	if err != nil {
		return nil, false, false, m.streamFailure(ctx, op, err)
	}
	if _, err := stream.Header(); err != nil {
		return nil, false, false, m.streamFailure(ctx, op, err)
	}
	for {
		placed, err := m.getPlaced(ctx, op, id)
		if err != nil {
			if ctx.Err() != nil {
				return nil, true, progress, ctxError(op, ctx)
			}
			// An unavailable answer is tried again within the same
			// 10 seconds as an unavailable event stream.
			return nil, !retryableStream(err), progress, err
		}
		progress = true
		if phaseOut(placed.GetPhase()) == want {
			out := machineOut(placed)
			return &out, true, progress, nil
		}
		if phaseOut(placed.GetWanted()) != want && placed.GetCalledOff() != nil {
			return nil, true, progress, &Error{
				Class: ClassConflict, Code: "called-off", Op: op,
				Message: placed.GetCalledOff().GetWhy(),
				Fields:  map[string]any{"machine": string(id)},
			}
		}
		event, err := stream.Recv()
		if err != nil {
			return nil, false, progress, m.streamFailure(ctx, op, err)
		}
		progress = true
		if calledOff := event.GetMachineCalledOff(); calledOff != nil {
			return nil, true, progress, &Error{
				Class: ClassConflict, Code: "called-off", Op: op,
				Message: calledOff.GetWhy(),
				Fields:  map[string]any{"machine": string(id)},
			}
		}
		if removed := event.GetMachineRemoved(); removed != nil {
			return nil, true, progress, &Error{
				Class: ClassMissing, Code: "no-such-machine", Op: op,
				Message: "the machine was removed while waiting",
				Fields:  map[string]any{"machine": string(id)},
			}
		}
	}
}

// streamFailure turns an event-stream error into the wait's error. The
// caller retries only an unavailable one; ctx ending wins over both.
func (m *MachineService) streamFailure(ctx context.Context, op string, err error) error {
	if ctx.Err() != nil {
		return ctxError(op, ctx)
	}
	return failure(op, err)
}

func retryableStream(err error) bool {
	var own *Error
	return errors.As(err, &own) && own.Class == ClassUnavailable
}
