package virtax

import (
	"context"

	networkpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/network"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

func networkOut(wire *modelpb.Network) Network {
	return Network{ID: NetworkID(wire.GetId()), Described: describedOut(wire.GetName(), wire.GetLabels())}
}

// Create makes a network and answers when virtax has taken it.
func (n *NetworkService) Create(ctx context.Context, d Described) (*Network, error) {
	var answer *modelpb.Network
	err := n.client.call(ctx, "Network.Create", func(ctx context.Context) error {
		var err error
		answer, err = n.client.networks().Create(ctx, &networkpb.CreateRequest{Described: describedIn(d)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := networkOut(answer)
	return &out, nil
}

// List answers every network matching f.
func (n *NetworkService) List(ctx context.Context, f Matching) ([]Network, error) {
	var answer *networkpb.ListAnswer
	err := n.client.call(ctx, "Network.List", func(ctx context.Context) error {
		var err error
		answer, err = n.client.networks().List(ctx, &networkpb.ListRequest{Matching: matchingIn(f)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Network, len(answer.GetNetworks()))
	for i, wire := range answer.GetNetworks() {
		out[i] = networkOut(wire)
	}
	return out, nil
}

// Remove removes a network. A network a machine still uses is refused with
// class conflict.
func (n *NetworkService) Remove(ctx context.Context, id NetworkID) error {
	if err := needID("Network.Remove", "network", string(id)); err != nil {
		return err
	}
	return n.client.call(ctx, "Network.Remove", func(ctx context.Context) error {
		_, err := n.client.networks().Remove(ctx, &networkpb.RemoveRequest{Network: string(id)})
		return err
	})
}
