package virtax

import (
	"context"
	"time"

	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
)

// Until waits for the machine to reach a phase, and asks nothing of it. It
// follows Cluster.Events for that machine: it opens the stream, waits for
// its headers, then reads the machine once with Machine.Get, and again
// after each event, so no change can be missed. A broken stream is opened
// again after a short pause that grows, and the machine is read again.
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
	for {
		machine, done, err := m.untilOnce(ctx, id, want)
		if done {
			return machine, err
		}
		if ctx.Err() != nil {
			return nil, ctxError(op, ctx)
		}
		select {
		case <-ctx.Done():
			return nil, ctxError(op, ctx)
		case <-time.After(pause):
		}
		pause = min(pause*2, 2*time.Second)
	}
}

// untilOnce follows one event stream. done is false when the stream broke
// and the wait should open another.
func (m *MachineService) untilOnce(ctx context.Context, id MachineID, want Phase) (*Machine, bool, error) {
	op := "Machine.Until"
	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	follow, machineID := true, string(id)
	stream, err := m.client.clusters().Events(m.client.withKey(streamCtx), &clusterpb.EventsRequest{
		Follow: &follow, Machine: &machineID,
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, true, ctxError(op, ctx)
		}
		return nil, false, nil
	}
	if _, err := stream.Header(); err != nil {
		if ctx.Err() != nil {
			return nil, true, ctxError(op, ctx)
		}
		return nil, false, nil
	}
	for {
		placed, err := m.getPlaced(ctx, op, id)
		if err != nil {
			if ctx.Err() != nil {
				return nil, true, ctxError(op, ctx)
			}
			return nil, true, err
		}
		if phaseOut(placed.GetPhase()) == want {
			out := machineOut(placed)
			return &out, true, nil
		}
		if phaseOut(placed.GetWanted()) != want && placed.GetCalledOff() != nil {
			return nil, true, &Error{
				Class: ClassConflict, Code: "called-off", Op: op,
				Message: placed.GetCalledOff().GetWhy(),
				Fields:  map[string]any{"machine": string(id)},
			}
		}
		event, err := stream.Recv()
		if err != nil {
			if ctx.Err() != nil {
				return nil, true, ctxError(op, ctx)
			}
			return nil, false, nil
		}
		if calledOff := event.GetMachineCalledOff(); calledOff != nil {
			return nil, true, &Error{
				Class: ClassConflict, Code: "called-off", Op: op,
				Message: calledOff.GetWhy(),
				Fields:  map[string]any{"machine": string(id)},
			}
		}
		if removed := event.GetMachineRemoved(); removed != nil {
			return nil, true, &Error{
				Class: ClassMissing, Code: "no-such-machine", Op: op,
				Message: "the machine was removed while waiting",
				Fields:  map[string]any{"machine": string(id)},
			}
		}
	}
}
