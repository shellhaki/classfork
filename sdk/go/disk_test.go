package virtax

import (
	"context"
	"testing"
)

func TestDisk(t *testing.T) {
	_, client := startFake(t)
	ctx := context.Background()

	disk, err := client.Disk.FromImage(ctx, "docker.io/library/nginx:1.29",
		Described{Name: "boot", Labels: map[string]string{"class": "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if disk.ID == "" || disk.Name != "boot" || disk.Labels["class"] != "a" || disk.Size == 0 {
		t.Fatalf("disk %+v", disk)
	}
	ready, err := client.Disk.Ready(ctx, disk.ID)
	if err != nil || !ready.Ready || ready.ID != disk.ID {
		t.Fatalf("ready %+v %v", ready, err)
	}
	got, err := client.Disk.Get(ctx, disk.ID)
	if err != nil || got.ID != disk.ID || got.Name != "boot" {
		t.Fatalf("get %+v %v", got, err)
	}

	copyDisk, err := client.Disk.Copy(ctx, disk.ID, Described{Name: "student"})
	if err != nil {
		t.Fatal(err)
	}
	if copyDisk.ID == disk.ID || copyDisk.Name != "student" {
		t.Fatalf("copy %+v", copyDisk)
	}
	if _, err := client.Disk.Ready(ctx, copyDisk.ID); err != nil {
		t.Fatal(err)
	}
	if err := client.Disk.Remove(ctx, copyDisk.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Disk.Get(ctx, copyDisk.ID); codeOf(err) != "no-such-disk" {
		t.Fatalf("removed copy: %v", err)
	}
	if err := client.Disk.Remove(ctx, disk.ID); err != nil {
		t.Fatal(err)
	}

	// Bad values are refused before anything is sent, and a missing disk
	// says so with the API's own code.
	if _, err := client.Disk.FromImage(ctx, "", Described{}); codeOf(err) != "not-given" {
		t.Fatalf("empty image: %v", err)
	}
	if _, err := client.Disk.Copy(ctx, "", Described{}); codeOf(err) != "not-given" {
		t.Fatalf("empty copy source: %v", err)
	}
	if _, err := client.Disk.Get(ctx, "dsk_nope"); codeOf(err) != "no-such-disk" {
		t.Fatalf("missing disk: %v", err)
	}
	if err := client.Disk.Remove(ctx, "dsk_nope"); codeOf(err) != "no-such-disk" {
		t.Fatalf("remove missing disk: %v", err)
	}
}
