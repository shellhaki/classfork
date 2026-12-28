package machines

import (
	"reflect"
	"strings"
	"testing"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

// The SDK client is a concrete type, so these tests cover only the pure
// logic that needs no server: egress shape, worker-memory summing, shell
// naming and interface compliance. Fork, capture, shell and removal paths
// are covered by the SDK's own fake-server tests plus cmd/bench on a real
// server; they cannot be faked here without a gRPC server.
func TestVirtaxImplementsMachines(t *testing.T) {
	t.Parallel()
	var m Machines = New(nil)
	if m == nil {
		t.Fatal("New(nil) is nil")
	}
}

func TestLessonPointAndLabels(t *testing.T) {
	t.Parallel()
	if lessonPoint != "lesson-ready" {
		t.Errorf("lessonPoint = %q, want %q", lessonPoint, "lesson-ready")
	}
	if want := map[string]string{"app": "classfork"}; !reflect.DeepEqual(ours, want) {
		t.Errorf("ours = %v, want %v", ours, want)
	}
}

func TestInternetOnShape(t *testing.T) {
	t.Parallel()
	if internetOn.Everything {
		t.Error("internetOn.Everything = true, want false (rules form)")
	}
	want := []virtax.Rule{
		{Action: virtax.Deny, To: "10.0.0.0/8"},
		{Action: virtax.Deny, To: "172.16.0.0/12"},
		{Action: virtax.Deny, To: "192.168.0.0/16"},
		{Action: virtax.Deny, To: "169.254.0.0/16"},
		{Action: virtax.Deny, To: "100.64.0.0/10"},
		{Action: virtax.Deny, To: "0.0.0.0/0", Protocol: "tcp", Ports: []uint16{25, 465, 587}},
		{Action: virtax.Allow, To: "0.0.0.0/0"},
	}
	if !reflect.DeepEqual(internetOn.Rules, want) {
		t.Errorf("internetOn.Rules = %+v, want %+v", internetOn.Rules, want)
	}
}

func TestInternetOffShape(t *testing.T) {
	t.Parallel()
	if internetOff.Everything {
		t.Error("internetOff.Everything = true, want false")
	}
	if internetOff.Rules != nil {
		t.Errorf("internetOff.Rules = %+v, want nil (Everything form)", internetOff.Rules)
	}
}

func TestEgressFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		on   bool
		want virtax.Egress
	}{
		{"on", true, internetOn},
		{"off", false, internetOff},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := egressFor(tt.on); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("egressFor(%v) = %+v, want %+v", tt.on, got, tt.want)
			}
		})
	}
}

func TestSumWorkerMemory(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name               string
		nodes              []virtax.Node
		given, used, total uint64
	}{
		{"none", nil, 0, 0, 0},
		{
			"worker only",
			[]virtax.Node{{Kind: "worker", MemoryGiven: 10, MemoryInUse: 3, MemoryTotal: 32}},
			10, 3, 32,
		},
		{
			"control and ingress ignored",
			[]virtax.Node{
				{Kind: "control", MemoryGiven: 99, MemoryInUse: 99, MemoryTotal: 99},
				{Kind: "ingress", MemoryGiven: 88, MemoryInUse: 88, MemoryTotal: 88},
				{Kind: "worker", MemoryGiven: 10, MemoryInUse: 3, MemoryTotal: 32},
				{Kind: "worker", MemoryGiven: 20, MemoryInUse: 4, MemoryTotal: 32},
			},
			30, 7, 64,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			given, used, total := sumWorkerMemory(tt.nodes)
			if given != tt.given || used != tt.used || total != tt.total {
				t.Errorf("sumWorkerMemory = (%d, %d, %d), want (%d, %d, %d)",
					given, used, total, tt.given, tt.used, tt.total)
			}
		})
	}
}

func TestKeepName(t *testing.T) {
	t.Parallel()
	if got, want := keepName("mch_123"), "cf-mch_123"; got != want {
		t.Errorf("keepName(mch_123) = %q, want %q", got, want)
	}
	if keepName("a") == keepName("b") {
		t.Error("keep names for different machines must differ")
	}
}

func TestReadMeminfo(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, text  string
		used, total uint64
	}{
		{"linux", "MemTotal:  100 kB\nMemFree:  10 kB\nMemAvailable:  60 kB\nHugePages_Total:  0\n", 40 << 10, 100 << 10},
		{"no available figure", "MemTotal: 100 kB\n", 0, 0},
		{"nonsense", "MemTotal: 1 kB\nMemAvailable: 2 kB\n", 0, 0},
		{"empty", "", 0, 0},
	} {
		if used, total := readMeminfo(strings.NewReader(tt.text)); used != tt.used || total != tt.total {
			t.Errorf("%s: readMeminfo = (%d, %d), want (%d, %d)", tt.name, used, total, tt.used, tt.total)
		}
	}
}
