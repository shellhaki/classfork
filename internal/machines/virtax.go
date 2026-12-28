package machines

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	virtax "github.com/shellhaki/classfork/sdk/go"
)

const lessonPoint = "lesson-ready" // the name of the template point

var ours = map[string]string{"app": "classfork"}

// Internet on, but no reaching private networks and no sending email.
// First match wins, so the denies must stay above the final allow.
var internetOn = virtax.Egress{Rules: []virtax.Rule{
	{Action: virtax.Deny, To: "10.0.0.0/8"},
	{Action: virtax.Deny, To: "172.16.0.0/12"},
	{Action: virtax.Deny, To: "192.168.0.0/16"},
	{Action: virtax.Deny, To: "169.254.0.0/16"},
	{Action: virtax.Deny, To: "100.64.0.0/10"}, // shared by carriers and clouds
	{Action: virtax.Deny, To: "0.0.0.0/0", Protocol: "tcp", Ports: []uint16{25, 465, 587}},
	{Action: virtax.Allow, To: "0.0.0.0/0"},
}}

var internetOff = virtax.Egress{Everything: false}

// egressFor returns the egress rules for a fork or an internet toggle. The
// rules must be set on every create: they are not relied on to carry over
// to a fork.
func egressFor(on bool) virtax.Egress {
	if on {
		return internetOn
	}
	return internetOff
}

// keepName names a kept shell. A fork copies running processes, so a fixed
// name could join the shell that was copied from the teacher.
func keepName(machineID string) string {
	return "cf-" + machineID
}

// sumWorkerMemory adds up only worker nodes. MemoryGiven is what is
// promised to machines and can exceed MemoryTotal; MemoryInUse is what
// the server is really using.
func sumWorkerMemory(nodes []virtax.Node) (given, used, total uint64) {
	for _, node := range nodes {
		if node.Kind == "worker" {
			given += node.MemoryGiven
			used += node.MemoryInUse
			total += node.MemoryTotal
		}
	}
	return given, used, total
}

type Virtax struct{ client *virtax.Client }

var _ Machines = (*Virtax)(nil)

func New(client *virtax.Client) *Virtax { return &Virtax{client} }

func (v *Virtax) fork(ctx context.Context, from virtax.PointID, name string) (ref Ref, err error) {
	about := virtax.Described{Name: name, Labels: ours}
	// One network per fork: machines on one network reach each other on
	// every port, and egress rules do not limit that.
	network, err := v.client.Network.Create(ctx, about)
	if err != nil {
		return Ref{}, fmt.Errorf("make a network for %s: %w", name, err)
	}
	made := Ref{Network: string(network.ID)}
	defer func() {
		if err != nil {
			err = errors.Join(err, v.cleanUp(ctx, made))
		}
	}()

	egress := egressFor(true)
	machine, err := v.client.Machine.Fork(ctx, from, virtax.ForkSpec{
		Described: about,
		Nets:      []virtax.Net{{Name: "eth0", Network: network.ID, Egress: &egress}},
	})
	if err != nil {
		return Ref{}, fmt.Errorf("fork %s: %w", name, err)
	}
	made.Machine = string(machine.ID)

	// Forks share machine ID and SSH host keys with the point they came
	// from, so each one gets its own identity before anyone uses it.
	short, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	done, err := v.client.Inside.Run(short, machine.ID, virtax.Command{
		// The name is what students see in their prompt. Without this it is a
		// long id that fills half of a phone's screen.
		Args: []string{"sh", "-c", `/opt/classfork/new-identity.sh && hostname classfork && echo "127.0.1.1 classfork" >> /etc/hosts`},
	})
	if err != nil {
		return Ref{}, fmt.Errorf("give %s its own identity: %w", name, err)
	}
	if done.Code != 0 || done.Signal != "" {
		return Ref{}, fmt.Errorf("new-identity.sh on %s ended with code %d signal %q: %s", name, done.Code, done.Signal, string(done.Stderr))
	}
	return made, nil
}

// cleanUp must work even when the caller has given up, so it does not end
// with ctx.
func (v *Virtax) cleanUp(ctx context.Context, ref Ref) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	return v.RemoveMachine(ctx, ref)
}

func (v *Virtax) RemoveMachine(ctx context.Context, ref Ref) error {
	if ref.Machine != "" {
		if err := v.client.Machine.RemoveAll(ctx, virtax.MachineID(ref.Machine)); err != nil {
			return fmt.Errorf("remove machine %s: %w", ref.Machine, err)
		}
	}
	if ref.Network == "" {
		return nil
	}
	err := v.client.Network.Remove(ctx, virtax.NetworkID(ref.Network))
	if errors.Is(err, virtax.ErrMissing) {
		return nil
	}
	return err
}

func (v *Virtax) StartTeacher(ctx context.Context, name string) (Ref, error) {
	points, err := v.client.Point.List(ctx, virtax.Matching{Name: lessonPoint})
	if err != nil {
		return Ref{}, err
	}
	if len(points) != 1 {
		return Ref{}, fmt.Errorf("want one point named %s, found %d", lessonPoint, len(points))
	}
	return v.fork(ctx, points[0].ID, name)
}

func (v *Virtax) capture(ctx context.Context, machine, name string) (virtax.PointID, error) {
	point, err := v.client.Machine.Capture(ctx, virtax.MachineID(machine),
		virtax.Described{Name: name, Labels: ours})
	if err != nil {
		return "", err
	}
	if _, err = v.client.Point.Ready(ctx, point.ID); err != nil {
		return "", errors.Join(err, v.dropPoint(ctx, point.ID))
	}
	return point.ID, nil
}

func (v *Virtax) dropPoint(ctx context.Context, id virtax.PointID) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	return v.client.Point.Remove(ctx, id)
}

func (v *Virtax) CaptureLesson(ctx context.Context, teacher Ref) (PointRef, error) {
	id, err := v.capture(ctx, teacher.Machine, "live-lesson")
	return PointRef{string(id)}, err
}

func (v *Virtax) ForkStudent(ctx context.Context, from PointRef, name string) (Ref, error) {
	return v.fork(ctx, virtax.PointID(from.Point), name)
}

// ResetStudent makes the new machine first, so a failed reset never leaves a
// student with nothing. When only removing the old one fails, the new Ref is
// valid and the error says what was left: check the Ref before the error.
func (v *Virtax) ResetStudent(ctx context.Context, old Ref, from PointRef, name string) (Ref, error) {
	next, err := v.ForkStudent(ctx, from, name)
	if err != nil {
		return Ref{}, err
	}
	return next, v.cleanUp(ctx, old)
}

func (v *Virtax) ForkForTeacher(ctx context.Context, student Ref, name string) (Ref, error) {
	point, err := v.capture(ctx, student.Machine, name)
	if err != nil {
		return Ref{}, err
	}
	ref, err := v.fork(ctx, point, name)
	dropErr := v.dropPoint(ctx, point)
	if dropErr != nil {
		if err != nil {
			return Ref{}, errors.Join(err, fmt.Errorf("drop point %s: %w", point, dropErr))
		}
		// The copy works, but its point was left behind and must be said.
		return ref, fmt.Errorf("the copy works, but its point %s was left: %w", point, dropErr)
	}
	return ref, err
}

func (v *Virtax) RemovePoint(ctx context.Context, ref PointRef) error {
	err := v.client.Point.Remove(ctx, virtax.PointID(ref.Point))
	if errors.Is(err, virtax.ErrMissing) {
		return nil
	}
	return err
}

type shell struct{ *virtax.Process }

func (s shell) Resize(cols, rows uint32) error {
	return s.Process.Resize(virtax.Size{Columns: cols, Rows: rows})
}

func (s shell) Wait() error {
	_, err := s.Process.Wait()
	return err
}

func (v *Virtax) OpenShell(
	ctx context.Context, ref Ref, cols, rows uint32, out io.Writer,
) (Shell, error) {
	// The caller owns ctx for as long as the shell lives: never pass a
	// web request's context here.
	process, _, err := v.client.Inside.Attach(ctx, virtax.MachineID(ref.Machine), virtax.Command{
		Args:     []string{"bash", "-l"},
		User:     "student",
		Dir:      "/home/student",
		Env:      map[string]string{"TERM": "xterm-256color", "HOME": "/home/student"},
		Terminal: &virtax.Size{Columns: cols, Rows: rows},
		Stdout:   out,
		Keep:     keepName(ref.Machine),
	})
	if err != nil {
		return nil, err
	}
	return shell{process}, nil
}

func (v *Virtax) SetInternet(ctx context.Context, ref Ref, on bool) error {
	_, err := v.client.Machine.Egress(ctx, virtax.MachineID(ref.Machine), "eth0", egressFor(on))
	return err
}

func (v *Virtax) ReadMemory(ctx context.Context) (Memory, error) {
	nodes, err := v.client.Cluster.Nodes(ctx)
	if err != nil {
		return Memory{}, err
	}
	list, err := v.client.Machine.List(ctx, virtax.Matching{Labels: ours})
	if err != nil {
		return Memory{}, err
	}
	memory := Memory{At: time.Now(), Machines: len(list)}
	memory.Given, memory.Used, memory.Total = sumWorkerMemory(nodes)
	// virtax passes on a worker's memory in use only after a big change, so
	// it can be hundreds of MiB behind. Read it here when this is the worker.
	if file, err := os.Open("/proc/meminfo"); err == nil {
		defer file.Close()
		if used, total := readMeminfo(file); used > 0 && total == memory.Total {
			memory.Used = used
		}
	}
	return memory, nil
}

// readMeminfo gives the bytes in use and in total, or zeros when unreadable.
func readMeminfo(from io.Reader) (used, total uint64) {
	var free uint64
	for lines := bufio.NewScanner(from); lines.Scan(); {
		var name string
		var kib uint64
		if n, _ := fmt.Sscanf(lines.Text(), "%s %d", &name, &kib); n != 2 {
			continue
		}
		switch name {
		case "MemTotal:":
			total = kib << 10
		case "MemAvailable:":
			free = kib << 10
		}
	}
	if free == 0 || free > total {
		return 0, 0
	}
	return total - free, total
}
