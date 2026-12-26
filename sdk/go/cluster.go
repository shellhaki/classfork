package virtax

import (
	"context"

	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
)

// Nodes answers every node of the cluster: its control nodes and its
// members, workers and ingresses alike.
func (c *ClusterService) Nodes(ctx context.Context) ([]Node, error) {
	var answer *clusterpb.NodesAnswer
	err := c.client.call(ctx, "Cluster.Nodes", func(ctx context.Context) error {
		var err error
		answer, err = c.client.clusters().Nodes(ctx, &clusterpb.NodesRequest{})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := []Node{}
	for _, control := range answer.GetControls() {
		out = append(out, Node{Kind: "control", Name: control.GetName(), MemoryTotal: control.GetMemoryTotal()})
	}
	for _, member := range answer.GetMembers() {
		node := Node{
			MemoryTotal: member.GetMemoryTotal(),
			MemoryGiven: member.GetMemoryGiven(),
			MemoryInUse: member.GetMemoryInUse(),
		}
		if worker := member.GetNode().GetWorker(); worker != nil {
			node.Kind, node.Name = "worker", worker.GetName()
		} else if ingress := member.GetNode().GetIngress(); ingress != nil {
			node.Kind, node.Name = "ingress", ingress.GetName()
		}
		out = append(out, node)
	}
	return out, nil
}
