package virtax

import (
	"context"
	"testing"
)

func TestNodes(t *testing.T) {
	_, client := startFake(t)
	nodes, err := client.Cluster.Nodes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var worker *Node
	for i := range nodes {
		if nodes[i].Name == "worker-1" {
			worker = &nodes[i]
		}
	}
	if worker == nil || worker.Kind != "worker" || worker.MemoryTotal == 0 || worker.MemoryGiven == 0 {
		t.Fatalf("nodes %+v", nodes)
	}
}
