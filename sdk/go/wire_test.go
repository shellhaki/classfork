package virtax

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Test 5: NoLeader twice, then success.
func TestNoLeaderRetries(t *testing.T) {
	state, client := startFake(t)
	state.mu.Lock()
	state.noLeaderLeft = 2
	state.mu.Unlock()
	start := time.Now()
	if _, err := client.Network.Create(context.Background(), Described{}); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Fatalf("retried too fast: %v", time.Since(start))
	}
}

// Test 5: NoLeader for ever stops after the limit. The limit is shortened
// by cancelling, and the retry loop must respect it.
func TestNoLeaderStops(t *testing.T) {
	state, client := startFake(t)
	state.mu.Lock()
	state.noLeaderLeft = 1000
	state.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	_, err := client.Network.Create(ctx, Described{})
	if err == nil {
		t.Fatal("should have failed")
	}
}

// Test 12: the key is sent on unary and stream calls, and in no error text.
func TestKeySentAndNeverInErrors(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	if _, err := client.Network.Create(ctx, Described{}); err != nil {
		t.Fatal(err)
	}
	disk, _ := client.Disk.FromImage(ctx, "img", Described{})
	machine, _ := client.Machine.Create(ctx, CreateSpec{From: FromOCI{Disk: disk.ID}})
	process, err := client.Inside.Exec(ctx, machine.ID, Command{
		Args: []string{"sh"}, Terminal: &Size{Columns: 80, Rows: 24},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = process.Write([]byte("exit\n"))
	if _, err := process.Wait(); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Machine.Until(ctx, machine.ID, Running); err != nil {
		t.Fatal(err)
	}
	state.mu.Lock()
	seen := append([]string(nil), state.authSeen...)
	state.mu.Unlock()
	found := 0
	for _, auth := range seen {
		if auth == "Bearer test-key" {
			found++
		}
	}
	if found < 3 {
		t.Fatalf("key seen %d times in %v", found, seen)
	}
	_, err = client.Machine.Get(ctx, "mch_nope")
	if err == nil || strings.Contains(err.Error(), "test-key") {
		t.Fatalf("error leaks key or missing: %v", err)
	}
}

// Test 13: endpoints.
func TestEndpoints(t *testing.T) {
	t.Setenv("VIRTAX_API", "")
	if _, err := Connect(context.Background(), Options{}); codeOf(err) != "no-api" {
		t.Fatalf("missing endpoint: %v", err)
	}
	for _, endpoint := range []string{
		"https://api.example.com/path", "https://api.example.com:8443",
		"host:7400", "host/path", "http://host", "https://127.0.0.1",
	} {
		if _, err := Connect(context.Background(), Options{Endpoint: endpoint}); codeOf(err) != "not-an-api" {
			t.Fatalf("%s: %v", endpoint, err)
		}
	}
	for _, endpoint := range []string{"https://api.example.com", "example.com", "127.0.0.1", "::1"} {
		client, err := Connect(context.Background(), Options{Endpoint: endpoint})
		if err != nil {
			t.Fatalf("%s: %v", endpoint, err)
		}
		_ = client.Close()
	}
}
