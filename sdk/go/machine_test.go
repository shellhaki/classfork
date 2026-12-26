package virtax

import (
	"context"
	"testing"

	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

// Test 10: each egress form and the nil one, read back from the request.
func TestEgressForms(t *testing.T) {
	state, client := startFake(t)
	ctx := context.Background()
	network, _ := client.Network.Create(ctx, Described{})
	disk, _ := client.Disk.FromImage(ctx, "img", Described{})
	forms := []*Egress{
		nil,
		{Everything: true},
		{Everything: false},
		{Rules: []Rule{}},
		{Rules: []Rule{{Action: Deny, To: "0.0.0.0/0"}, {Action: Allow, To: "10.0.0.0/8", Protocol: "tcp", Ports: []uint16{443}}}},
	}
	for _, form := range forms {
		if _, err := client.Machine.Create(ctx, CreateSpec{
			From: FromOCI{Disk: disk.ID},
			Nets: []Net{{Name: "main", Network: network.ID, Egress: form}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	state.mu.Lock()
	sent := append([]*modelpb.Egress(nil), state.egresses...)
	state.mu.Unlock()
	if len(sent) != len(forms) {
		t.Fatalf("sent %d", len(sent))
	}
	if sent[0] != nil {
		t.Fatal("nil egress must be left out")
	}
	if !sent[1].GetEverything() || sent[2].GetEverything() {
		t.Fatal("everything form")
	}
	if sent[3].GetRules() == nil || len(sent[3].GetRules().GetRules()) != 0 {
		t.Fatal("empty rules must be sent as rules")
	}
	rules := sent[4].GetRules().GetRules()
	if len(rules) != 2 || rules[0].GetAction() != modelpb.Rule_ACTION_DENY ||
		rules[1].GetAction() != modelpb.Rule_ACTION_ALLOW ||
		rules[1].GetProtocol() != modelpb.Rule_PROTOCOL_TCP || rules[1].GetPorts()[0].GetPort() != 443 {
		t.Fatalf("rules: %+v", rules)
	}
	// Bad rules are refused before anything is sent.
	if _, err := client.Machine.Egress(ctx, "mch_1", "main", Egress{Rules: []Rule{{Action: "maybe", To: "0.0.0.0/0"}}}); codeOf(err) != "not-a-rule" {
		t.Fatalf("bad action: %v", err)
	}
}
