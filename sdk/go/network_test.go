package virtax

import (
	"context"
	"testing"
)

func TestNetwork(t *testing.T) {
	_, client := startFake(t)
	ctx := context.Background()

	network, err := client.Network.Create(ctx,
		Described{Name: "class", Labels: map[string]string{"room": "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if network.ID == "" || network.Name != "class" || network.Labels["room"] != "1" {
		t.Fatalf("network %+v", network)
	}
	other, err := client.Network.Create(ctx, Described{Name: "other"})
	if err != nil {
		t.Fatal(err)
	}

	all, err := client.Network.List(ctx, Matching{})
	if err != nil || len(all) != 2 {
		t.Fatalf("list all: %+v %v", all, err)
	}
	byName, err := client.Network.List(ctx, Matching{Name: "class"})
	if err != nil || len(byName) != 1 || byName[0].ID != network.ID {
		t.Fatalf("list by name: %+v %v", byName, err)
	}
	byLabel, err := client.Network.List(ctx, Matching{Labels: map[string]string{"room": "1"}})
	if err != nil || len(byLabel) != 1 || byLabel[0].ID != network.ID {
		t.Fatalf("list by label: %+v %v", byLabel, err)
	}

	// A network a machine still uses is refused with class conflict.
	disk, err := client.Disk.FromImage(ctx, "img", Described{})
	if err != nil {
		t.Fatal(err)
	}
	machine, err := client.Machine.Create(ctx, CreateSpec{
		From: FromOCI{Disk: disk.ID},
		Nets: []Net{{Name: "main", Network: network.ID, Egress: &Egress{Everything: false}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Network.Remove(ctx, network.ID); codeOf(err) != "network-in-use" {
		t.Fatalf("remove in use: %v", err)
	}
	if err := client.Machine.RemoveAll(ctx, machine.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Network.Remove(ctx, network.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Network.Remove(ctx, other.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Network.Remove(ctx, network.ID); codeOf(err) != "no-such-network" {
		t.Fatalf("remove gone network: %v", err)
	}
	if err := client.Network.Remove(ctx, ""); codeOf(err) != "not-given" {
		t.Fatalf("empty network id: %v", err)
	}
}
