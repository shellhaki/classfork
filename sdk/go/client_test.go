package virtax

import (
	"context"
	"testing"
)

func TestConnectFromEnv(t *testing.T) {
	t.Setenv("VIRTAX_API", "https://api.example.com")
	t.Setenv("VIRTAX_API_KEY", "secret")
	client, err := Connect(context.Background(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = client.Close() }()
	if client.Machine == nil || client.Inside == nil || client.Cluster == nil {
		t.Fatal("services missing")
	}
}
