package virtax

import (
	"testing"

	clusterstate "github.com/shellhaki/classfork/sdk/go/internal/pb/cluster"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

func TestTypes(t *testing.T) {
	// Phases and actions carry the API's own words.
	phases := map[Phase]string{
		Stopped: "stopped", Running: "running",
		Paused: "paused", Hibernated: "hibernated",
	}
	for phase, word := range phases {
		if string(phase) != word {
			t.Fatalf("phase %q, want %q", phase, word)
		}
	}
	if Allow != "allow" || Deny != "deny" {
		t.Fatalf("actions %q %q", Allow, Deny)
	}

	// Every wire phase maps to its Phase, in both Phase and Wanted.
	wire := map[modelpb.Phase]Phase{
		modelpb.Phase_PHASE_STOPPED:    Stopped,
		modelpb.Phase_PHASE_RUNNING:    Running,
		modelpb.Phase_PHASE_PAUSED:     Paused,
		modelpb.Phase_PHASE_HIBERNATED: Hibernated,
	}
	for in, want := range wire {
		if got := phaseOut(in); got != want {
			t.Fatalf("phaseOut(%v) = %q, want %q", in, got, want)
		}
	}
	starting := machineOut(&clusterstate.Placed{
		Id: "mch_1", Phase: modelpb.Phase_PHASE_STOPPED, Wanted: modelpb.Phase_PHASE_RUNNING,
	})
	if starting.Phase != Stopped || starting.Wanted != Running {
		t.Fatalf("starting machine %+v", starting)
	}

	// Empty Described and Matching fields are left out of the request,
	// because virtax refuses empty names; set fields are copied, not
	// shared with the caller's map.
	if describedIn(Described{}).Name != nil || describedIn(Described{}).Labels != nil {
		t.Fatal("empty Described must send neither name nor labels")
	}
	labels := map[string]string{"a": "1"}
	sent := describedIn(Described{Name: "x", Labels: labels})
	labels["a"] = "changed"
	if sent.GetName() != "x" || sent.GetLabels().GetLabels()["a"] != "1" {
		t.Fatalf("describedIn %+v", sent)
	}
	if matchingIn(Matching{}).Name != nil || matchingIn(Matching{}).Labels != nil {
		t.Fatal("empty Matching must send neither name nor labels")
	}

	// FromOCI and FromPoint are the two ways a machine starts.
	var _ From = FromOCI{}
	var _ From = FromPoint{}
}
