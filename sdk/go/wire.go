package virtax

import (
	"context"
	"time"

	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

// call runs one unary call of the API. It retries only when the error
// detail is virtax.cluster.NoLeader, which means nothing was done: it waits
// 200ms, doubling to 1s, for at most 10s in total. It never retries
// virtax.cluster.OutcomeUnknown, which is returned with code
// outcome-unknown.
func (c *Client) call(ctx context.Context, op string, run func(context.Context) error) error {
	limit := c.noLeaderLimit
	if limit <= 0 {
		limit = 10 * time.Second
	}
	deadline := time.Now().Add(limit)
	wait := 200 * time.Millisecond
	for {
		err := run(c.withKey(ctx))
		if err == nil {
			return nil
		}
		if detailType(err) != "virtax.cluster.NoLeader" {
			if ctx.Err() != nil {
				return ctxError(op, ctx)
			}
			return failure(op, err)
		}
		if time.Now().Add(wait).After(deadline) {
			return failure(op, err)
		}
		select {
		case <-ctx.Done():
			return ctxError(op, ctx)
		case <-time.After(wait):
		}
		wait = min(wait*2, time.Second)
	}
}

// ctxError is the error a wait or call ends with when its context ends, so
// errors.Is(err, ctx.Err()) is true.
func ctxError(op string, ctx context.Context) error {
	return &ctxFailure{op: op, err: ctx.Err()}
}

type ctxFailure struct {
	op  string
	err error
}

func (e *ctxFailure) Error() string { return "virtax: " + e.op + ": " + e.err.Error() }
func (e *ctxFailure) Unwrap() error { return e.err }

func describedIn(d Described) *modelpb.Described {
	out := &modelpb.Described{}
	if d.Name != "" {
		out.Name = &d.Name
	}
	if len(d.Labels) > 0 {
		labels := make(map[string]string, len(d.Labels))
		for k, v := range d.Labels {
			labels[k] = v
		}
		out.Labels = &modelpb.Labels{Labels: labels}
	}
	return out
}

func matchingIn(m Matching) *modelpb.Matching {
	out := &modelpb.Matching{}
	if m.Name != "" {
		out.Name = &m.Name
	}
	if len(m.Labels) > 0 {
		out.Labels = make(map[string]string, len(m.Labels))
		for k, v := range m.Labels {
			out.Labels[k] = v
		}
	}
	return out
}

func describedOut(name string, labels map[string]string) Described {
	out := Described{Name: name}
	if len(labels) > 0 {
		out.Labels = make(map[string]string, len(labels))
		for k, v := range labels {
			out.Labels[k] = v
		}
	}
	return out
}

func needID(op, what, id string) error {
	if id == "" {
		return invalid(op, "not-given", "no %s given", what)
	}
	return nil
}
