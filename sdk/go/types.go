package virtax

import "io"

// MachineID is the id of a machine.
type MachineID string

// DiskID is the id of a disk.
type DiskID string

// PointID is the id of a point, a frozen machine.
type PointID string

// NetworkID is the id of a network.
type NetworkID string

// Described is the name and labels a thing is made with. Empty fields are
// left out of the request, because virtax refuses empty names.
type Described struct {
	Name   string
	Labels map[string]string
}

// Matching picks things by name and labels in a list call. Empty fields
// match everything.
type Matching struct {
	Name   string
	Labels map[string]string
}

// Network is a network machines can join.
type Network struct {
	ID NetworkID
	Described
}

// Disk is a disk. Ready is false while virtax is still making it.
type Disk struct {
	ID    DiskID
	Size  uint64
	Ready bool
	Described
}

// Point is a frozen machine. Disks names its disks by device name; the boot
// disk is "boot". Ready is false while virtax is still capturing it.
type Point struct {
	ID    PointID
	Of    MachineID
	Disks map[string]DiskID
	Ready bool
	Described
}

// Phase is where a machine is in its life.
type Phase string

// The phases a machine can be in.
const (
	Stopped    Phase = "stopped"
	Running    Phase = "running"
	Paused     Phase = "paused"
	Hibernated Phase = "hibernated"
)

// Machine is a machine as virtax last said it is. Phase is where it is and
// Wanted is where virtax has been asked to take it; a machine still
// starting is stopped with Wanted running. Memory is in bytes. On is the
// worker it runs on, and is empty when it runs nowhere.
type Machine struct {
	ID     MachineID
	Phase  Phase
	Wanted Phase
	CPUs   uint32
	Memory uint64
	On     string
	Described
}

// Action is what an egress rule does with traffic it matches.
type Action string

// The actions an egress rule can take.
const (
	Allow Action = "allow"
	Deny  Action = "deny"
)

// Rule is one egress rule. The first rule that matches wins, and traffic
// that matches no rule is allowed. Protocol is "", "tcp", "udp" or "icmp";
// empty means every protocol. Ports empty means every port.
type Rule struct {
	Action   Action
	To       string // CIDR
	Protocol string
	Ports    []uint16
}

// Egress says what may leave a net. Exactly one of the two is used: Rules
// when it is not nil, Everything when it is. An empty but non-nil Rules
// sends no rules, which lets everything out, because traffic that matches
// no rule is allowed.
type Egress struct {
	Everything bool
	Rules      []Rule
}

// Net joins a machine to a network under a name. A nil Egress is left out
// of the request, as virtax's own SDKs do: virtax then decides, and may let
// everything out. Code running other people's machines should always set
// it.
type Net struct {
	Name    string
	Network NetworkID
	Egress  *Egress
}

// Block attaches a disk to a machine under a name. MountAt, when set, is
// where virtax mounts it inside.
type Block struct {
	Name    string
	Disk    DiskID
	MountAt string
}

// From is what a machine starts from: FromOCI or FromPoint.
type From interface{ from() }

// FromOCI starts a machine from a disk made from an OCI image. CPUs 0 means
// 1 and Memory 0 means 1 GiB, as vx does. Command is what runs inside;
// empty means the image's own command.
type FromOCI struct {
	Disk    DiskID
	CPUs    uint32
	Memory  uint64 // bytes
	Command []string
}

func (FromOCI) from() {}

// FromPoint starts a machine from a point, carrying on from where the point
// was frozen. Disk is a copy of the point's boot disk. The machine takes
// its size and command from the point; neither can be set.
type FromPoint struct {
	Point PointID
	Disk  DiskID
}

func (FromPoint) from() {}

// CreateSpec is a machine to create.
type CreateSpec struct {
	Described
	From   From
	Nets   []Net
	Blocks []Block
}

// ForkSpec is a fork to make: how it is described and the nets it joins.
// Each fork should join a network of its own, because machines on one
// network reach each other on every port.
type ForkSpec struct {
	Described
	Nets []Net
}

// Size is a terminal's size, in columns and rows.
type Size struct{ Columns, Rows uint32 }

// Command is a command to run inside a machine. User empty means root, as
// virtax does. Terminal nil means no terminal; with a terminal, everything
// is written to Stdout. Stdout and Stderr nil discard. Keep, when set,
// names the command and leaves it running when this client goes away, so it
// can be joined again with Join or Attach.
type Command struct {
	Args     []string
	User     string
	Dir      string
	Env      map[string]string
	Terminal *Size
	Stdout   io.Writer
	Stderr   io.Writer
	Keep     string
}

// Exit is how a command ended. Signal is set when a signal ended it. Taken
// means another caller joined a kept command; it still runs.
type Exit struct {
	Code   int
	Signal string
	Taken  bool
}

// Result is a finished command with its output collected. An exit code
// other than 0 is a result, not an error.
type Result struct {
	Exit
	Stdout, Stderr []byte
}

// Node is one node of the cluster. Kind is "control", "ingress" or
// "worker". The memory numbers are in bytes and are 0 when the node has
// not said. MemoryGiven is promised to machines and can be more than
// MemoryTotal.
type Node struct {
	Kind        string
	Name        string
	MemoryTotal uint64
	MemoryGiven uint64
	MemoryInUse uint64
}
