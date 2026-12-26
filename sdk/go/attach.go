package virtax

import (
	"context"
	"time"
)

// Attach joins the kept command named cmd.Keep, or starts it when there is
// none, and answers whether it joined one that was already running. It
// calls Inside.Join first and waits up to 300ms for an early failure,
// because joining a missing command can appear to succeed and fail only on
// the first read, with no-such-exec. Then it calls Inside.Exec to start the
// command; if that answers exec-name-taken, someone else won the race, so
// it joins once more. After a successful join it resizes the terminal to
// cmd.Terminal when one is given. The ctx given here lives as long as the
// process, as with exec.CommandContext.
func (i *InsideService) Attach(ctx context.Context, id MachineID, cmd Command) (p *Process, joined bool, err error) {
	op := "Inside.Attach"
	if err := checkCommand(op, id, cmd); err != nil {
		return nil, false, err
	}
	if cmd.Keep == "" {
		return nil, false, invalid(op, "not-given", "Attach needs Command.Keep to name the kept command")
	}
	process, err := i.Join(ctx, id, cmd.Keep, cmd.Stdout, cmd.Stderr)
	if err != nil {
		if codeOf(err) != "no-such-exec" {
			return nil, false, err
		}
	} else {
		select {
		case <-process.done:
			if ctx.Err() != nil {
				return nil, false, ctxError(op, ctx)
			}
			if codeOf(process.err) != "no-such-exec" {
				return process, true, nil
			}
		case <-time.After(300 * time.Millisecond):
			if cmd.Terminal != nil {
				_ = process.Resize(*cmd.Terminal)
			}
			return process, true, nil
		case <-ctx.Done():
			_ = process.Close()
			return nil, false, ctxError(op, ctx)
		}
	}
	process, err = i.Exec(ctx, id, cmd)
	if err != nil {
		if codeOf(err) != "exec-name-taken" {
			return nil, false, err
		}
		process, err = i.Join(ctx, id, cmd.Keep, cmd.Stdout, cmd.Stderr)
		if err != nil {
			return nil, false, err
		}
		if cmd.Terminal != nil {
			_ = process.Resize(*cmd.Terminal)
		}
		return process, true, nil
	}
	// Exec can also fail late with exec-name-taken, on the first read.
	select {
	case <-process.done:
		if ctx.Err() != nil {
			return nil, false, ctxError(op, ctx)
		}
		if codeOf(process.err) == "exec-name-taken" {
			joinedProcess, joinErr := i.Join(ctx, id, cmd.Keep, cmd.Stdout, cmd.Stderr)
			if joinErr != nil {
				return nil, false, joinErr
			}
			if cmd.Terminal != nil {
				_ = joinedProcess.Resize(*cmd.Terminal)
			}
			return joinedProcess, true, nil
		}
		return process, false, nil
	case <-time.After(300 * time.Millisecond):
		return process, false, nil
	case <-ctx.Done():
		_ = process.Close()
		return nil, false, ctxError(op, ctx)
	}
}
