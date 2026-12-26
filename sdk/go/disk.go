package virtax

import (
	"context"

	diskpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/disk"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

func diskOut(wire *modelpb.Disk) Disk {
	return Disk{
		ID:        DiskID(wire.GetId()),
		Size:      wire.GetSize(),
		Ready:     wire.GetReady(),
		Described: describedOut(wire.GetName(), wire.GetLabels()),
	}
}

// FromImage starts making a disk from an OCI image and answers at once,
// with a disk that is not ready yet. Ready waits for it.
func (d *DiskService) FromImage(ctx context.Context, image string, desc Described) (*Disk, error) {
	if image == "" {
		return nil, invalid("Disk.FromImage", "not-given", "no image given")
	}
	var answer *modelpb.Disk
	err := d.client.call(ctx, "Disk.FromImage", func(ctx context.Context) error {
		var err error
		answer, err = d.client.disks().FromImage(ctx, &diskpb.FromImageRequest{Image: image, Described: describedIn(desc)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := diskOut(answer)
	return &out, nil
}

// Copy starts copying a disk and answers at once, with a disk that is not
// ready yet. Ready waits for it.
func (d *DiskService) Copy(ctx context.Context, from DiskID, desc Described) (*Disk, error) {
	if err := needID("Disk.Copy", "disk", string(from)); err != nil {
		return nil, err
	}
	var answer *modelpb.Disk
	err := d.client.call(ctx, "Disk.Copy", func(ctx context.Context) error {
		var err error
		answer, err = d.client.disks().Copy(ctx, &diskpb.CopyRequest{Disk: string(from), Described: describedIn(desc)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := diskOut(answer)
	return &out, nil
}

// Ready waits until the disk is ready and answers it. It ends when ctx
// ends.
func (d *DiskService) Ready(ctx context.Context, id DiskID) (*Disk, error) {
	if err := needID("Disk.Ready", "disk", string(id)); err != nil {
		return nil, err
	}
	var answer *modelpb.Disk
	err := d.client.call(ctx, "Disk.Ready", func(ctx context.Context) error {
		var err error
		answer, err = d.client.disks().Ready(ctx, &diskpb.ReadyRequest{Disk: string(id)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := diskOut(answer)
	return &out, nil
}

// Get answers one disk.
func (d *DiskService) Get(ctx context.Context, id DiskID) (*Disk, error) {
	if err := needID("Disk.Get", "disk", string(id)); err != nil {
		return nil, err
	}
	var answer *modelpb.Disk
	err := d.client.call(ctx, "Disk.Get", func(ctx context.Context) error {
		var err error
		answer, err = d.client.disks().Get(ctx, &diskpb.GetRequest{Disk: string(id)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := diskOut(answer)
	return &out, nil
}

// Remove removes a disk. A disk a machine uses is refused with code
// disk-in-use, and one a point holds with disk-held-by-point; removing
// the point removes its frozen disks with it.
func (d *DiskService) Remove(ctx context.Context, id DiskID) error {
	if err := needID("Disk.Remove", "disk", string(id)); err != nil {
		return err
	}
	return d.client.call(ctx, "Disk.Remove", func(ctx context.Context) error {
		_, err := d.client.disks().Remove(ctx, &diskpb.RemoveRequest{Disk: string(id)})
		return err
	})
}
