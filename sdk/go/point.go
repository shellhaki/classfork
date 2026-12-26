package virtax

import (
	"context"

	pointpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/point"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

func pointOut(wire *modelpb.Point) Point {
	out := Point{
		ID:        PointID(wire.GetId()),
		Of:        MachineID(wire.GetOf()),
		Disks:     map[string]DiskID{},
		Ready:     wire.GetReady(),
		Described: describedOut(wire.GetName(), wire.GetLabels()),
	}
	for _, disk := range wire.GetDisks() {
		out.Disks[disk.GetName()] = DiskID(disk.GetDisk())
	}
	return out
}

// Get answers one point.
func (p *PointService) Get(ctx context.Context, id PointID) (*Point, error) {
	if err := needID("Point.Get", "point", string(id)); err != nil {
		return nil, err
	}
	var answer *modelpb.Point
	err := p.client.call(ctx, "Point.Get", func(ctx context.Context) error {
		var err error
		answer, err = p.client.points().Get(ctx, &pointpb.GetRequest{Point: string(id)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := pointOut(answer)
	return &out, nil
}

// List answers every point matching f.
func (p *PointService) List(ctx context.Context, f Matching) ([]Point, error) {
	var answer *pointpb.ListAnswer
	err := p.client.call(ctx, "Point.List", func(ctx context.Context) error {
		var err error
		answer, err = p.client.points().List(ctx, &pointpb.ListRequest{Matching: matchingIn(f)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Point, len(answer.GetPoints()))
	for i, wire := range answer.GetPoints() {
		out[i] = pointOut(wire)
	}
	return out, nil
}

// Ready waits until the point is ready and answers it. It ends when ctx
// ends.
func (p *PointService) Ready(ctx context.Context, id PointID) (*Point, error) {
	if err := needID("Point.Ready", "point", string(id)); err != nil {
		return nil, err
	}
	var answer *modelpb.Point
	err := p.client.call(ctx, "Point.Ready", func(ctx context.Context) error {
		var err error
		answer, err = p.client.points().Ready(ctx, &pointpb.ReadyRequest{Point: string(id)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := pointOut(answer)
	return &out, nil
}

// Remove removes a point and its frozen disks with it. Disks copied from
// them, and machines made from the point, stay.
func (p *PointService) Remove(ctx context.Context, id PointID) error {
	if err := needID("Point.Remove", "point", string(id)); err != nil {
		return err
	}
	return p.client.call(ctx, "Point.Remove", func(ctx context.Context) error {
		_, err := p.client.points().Remove(ctx, &pointpb.RemoveRequest{Point: string(id)})
		return err
	})
}
