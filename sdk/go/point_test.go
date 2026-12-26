package virtax

import (
	"context"
	"testing"
)

func TestPoint(t *testing.T) {
	_, client := startFake(t)
	ctx := context.Background()

	disk, err := client.Disk.FromImage(ctx, "img", Described{Name: "boot"})
	if err != nil {
		t.Fatal(err)
	}
	machine, err := client.Machine.Create(ctx, CreateSpec{
		Described: Described{Name: "teacher"}, From: FromOCI{Disk: disk.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	point, err := client.Machine.Capture(ctx, machine.ID, Described{Name: "lesson"})
	if err != nil {
		t.Fatal(err)
	}
	if point.ID == "" || point.Of != machine.ID || point.Name != "lesson" {
		t.Fatalf("point %+v", point)
	}
	if point.Disks["boot"] != disk.ID {
		t.Fatalf("point disks %+v, want boot=%s", point.Disks, disk.ID)
	}

	ready, err := client.Point.Ready(ctx, point.ID)
	if err != nil || !ready.Ready || ready.ID != point.ID {
		t.Fatalf("ready %+v %v", ready, err)
	}
	got, err := client.Point.Get(ctx, point.ID)
	if err != nil || got.ID != point.ID || got.Disks["boot"] != disk.ID {
		t.Fatalf("get %+v %v", got, err)
	}
	byName, err := client.Point.List(ctx, Matching{Name: "lesson"})
	if err != nil || len(byName) != 1 || byName[0].ID != point.ID {
		t.Fatalf("list by name: %+v %v", byName, err)
	}
	none, err := client.Point.List(ctx, Matching{Name: "nope"})
	if err != nil || len(none) != 0 {
		t.Fatalf("list none: %+v %v", none, err)
	}

	if err := client.Point.Remove(ctx, point.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Point.Get(ctx, point.ID); codeOf(err) != "no-such-point" {
		t.Fatalf("removed point: %v", err)
	}
	if err := client.Point.Remove(ctx, point.ID); codeOf(err) != "no-such-point" {
		t.Fatalf("remove gone point: %v", err)
	}
	if _, err := client.Point.Get(ctx, ""); codeOf(err) != "not-given" {
		t.Fatalf("empty point id: %v", err)
	}
}
