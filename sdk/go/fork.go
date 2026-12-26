package virtax

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Fork starts a machine from a point and answers once it runs. It calls
// Point.Ready, then Disk.Copy and Disk.Ready for the point's boot disk and
// every other disk it has (each copy carries spec.Described, so a copy
// left behind says whose it is), then Machine.Create with the point and the
// copied boot disk (the other copies are attached under the same names),
// then Machine.Until for the running phase. A fork takes its size and
// command from the point, so neither is sent.
//
// If a step fails, Fork removes what the earlier steps made, with a fresh
// context that has its own 30-second limit, because the caller's may
// already be cancelled. It returns the original error, joined with any
// clean-up error. The exception is outcome-unknown on create: the machine
// may exist, so Fork removes nothing, and says in the error every disk
// copy that was left. Outcome-unknown from a disk copy says that a copy
// may have been left, and the copies already made are still removed.
func (m *MachineService) Fork(ctx context.Context, from PointID, spec ForkSpec) (*Machine, error) {
	op := "Machine.Fork"
	if err := needID(op, "point", string(from)); err != nil {
		return nil, err
	}
	point, err := m.client.Point.Ready(ctx, from)
	if err != nil {
		return nil, err
	}
	if _, ok := point.Disks["boot"]; !ok {
		return nil, invalid(op, "no-boot-disk", "point %s has no disk named boot", from)
	}
	copies := map[string]DiskID{}
	cleanup := func(cause error) error {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var errs []error
		for _, copyID := range copies {
			if err := m.client.Disk.Remove(ctx, copyID); err != nil && codeOf(err) != "no-such-disk" {
				errs = append(errs, err)
			}
		}
		if len(errs) > 0 {
			return errors.Join(append([]error{cause}, errs...)...)
		}
		return cause
	}
	names := make([]string, 0, len(point.Disks))
	for name := range point.Disks {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		disk := point.Disks[name]
		copyDisk, err := m.client.Disk.Copy(ctx, disk, spec.Described)
		if err != nil {
			if codeOf(err) == "outcome-unknown" {
				err = fmt.Errorf("%w (a copy of disk %s for %q may have been left)", err, disk, name)
			}
			return nil, cleanup(err)
		}
		copies[name] = copyDisk.ID
		if _, err := m.client.Disk.Ready(ctx, copyDisk.ID); err != nil {
			return nil, cleanup(err)
		}
	}
	blocks := []Block{}
	for _, name := range names {
		if name != "boot" {
			blocks = append(blocks, Block{Name: name, Disk: copies[name]})
		}
	}
	machine, err := m.Create(ctx, CreateSpec{
		Described: spec.Described,
		From:      FromPoint{Point: from, Disk: copies["boot"]},
		Nets:      spec.Nets,
		Blocks:    blocks,
	})
	if err != nil {
		if codeOf(err) == "outcome-unknown" {
			left := make([]string, 0, len(copies))
			for _, name := range names {
				left = append(left, fmt.Sprintf("%s=%s", name, copies[name]))
			}
			return nil, fmt.Errorf("%w (the machine may exist; disk copies left: %s)", err, strings.Join(left, ", "))
		}
		return nil, cleanup(err)
	}
	running, err := m.Until(ctx, machine.ID, Running)
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var errs []error
		if removeErr := m.RemoveAll(ctx, machine.ID); removeErr != nil {
			errs = append(errs, removeErr)
		}
		// Copies the machine did not report are still ours to remove.
		for _, name := range names {
			if diskErr := m.client.Disk.Remove(ctx, copies[name]); diskErr != nil && codeOf(diskErr) != "no-such-disk" {
				errs = append(errs, diskErr)
			}
		}
		if len(errs) > 0 {
			return nil, errors.Join(append([]error{err}, errs...)...)
		}
		return nil, err
	}
	return running, nil
}

// RemoveAll stops the machine by force unless both its phase and its
// wanted phase are stopped or hibernated (a machine still starting is
// stopped but wanted running, and virtax refuses to remove it until it is
// wanted stopped), waits until it has stopped, removes it, and removes
// every disk it leaves. It calls Machine.Get, Machine.Stop, Machine.Until,
// Machine.Remove and Disk.Remove. If one disk fails, it goes on with the
// rest and returns every error joined. A machine that is already gone is
// not an error here.
func (m *MachineService) RemoveAll(ctx context.Context, id MachineID) error {
	op := "Machine.RemoveAll"
	if err := needID(op, "machine", string(id)); err != nil {
		return err
	}
	machine, err := m.Get(ctx, id)
	if err != nil {
		if codeOf(err) == "no-such-machine" {
			return nil
		}
		return err
	}
	settled := func(phase Phase) bool { return phase == Stopped || phase == Hibernated }
	if !settled(machine.Phase) || !settled(machine.Wanted) {
		if err := m.Stop(ctx, id, true); err != nil {
			if codeOf(err) == "no-such-machine" {
				return nil
			}
			return err
		}
		if _, err := m.Until(ctx, id, Stopped); err != nil {
			if codeOf(err) == "no-such-machine" {
				return nil
			}
			return err
		}
	}
	left, err := m.Remove(ctx, id)
	if err != nil {
		if codeOf(err) == "no-such-machine" {
			return nil
		}
		return err
	}
	var errs []error
	for _, disk := range left {
		if err := m.client.Disk.Remove(ctx, disk); err != nil && codeOf(err) != "no-such-disk" {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
