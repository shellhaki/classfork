package virtax

import (
	"context"
	"net"

	clusterstate "github.com/shellhaki/classfork/sdk/go/internal/pb/cluster"
	machinepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/machine"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
)

func phaseOut(wire modelpb.Phase) Phase {
	switch wire {
	case modelpb.Phase_PHASE_RUNNING:
		return Running
	case modelpb.Phase_PHASE_PAUSED:
		return Paused
	case modelpb.Phase_PHASE_HIBERNATED:
		return Hibernated
	default:
		return Stopped
	}
}

func machineOut(wire *clusterstate.Placed) Machine {
	return Machine{
		ID:        MachineID(wire.GetId()),
		Phase:     phaseOut(wire.GetPhase()),
		Wanted:    phaseOut(wire.GetWanted()),
		CPUs:      wire.GetShape().GetCpus(),
		Memory:    wire.GetShape().GetMemory(),
		On:        wire.GetOn(),
		Described: describedOut(wire.GetName(), wire.GetLabels()),
	}
}

func egressIn(op string, egress Egress) (*modelpb.Egress, error) {
	if egress.Rules == nil {
		return &modelpb.Egress{Egress: &modelpb.Egress_Everything{Everything: egress.Everything}}, nil
	}
	rules := make([]*modelpb.Rule, len(egress.Rules))
	for i, rule := range egress.Rules {
		var action modelpb.Rule_Action
		switch rule.Action {
		case Allow:
			action = modelpb.Rule_ACTION_ALLOW
		case Deny:
			action = modelpb.Rule_ACTION_DENY
		default:
			return nil, invalid(op, "not-a-rule", "rule %d has action %q, not allow or deny", i, rule.Action)
		}
		if _, _, err := net.ParseCIDR(rule.To); err != nil {
			return nil, invalid(op, "not-a-rule", "rule %d goes to %q, which is not a CIDR block", i, rule.To)
		}
		wire := &modelpb.Rule{Action: action, To: rule.To}
		if rule.Protocol != "" {
			var protocol modelpb.Rule_Protocol
			switch rule.Protocol {
			case "tcp":
				protocol = modelpb.Rule_PROTOCOL_TCP
			case "udp":
				protocol = modelpb.Rule_PROTOCOL_UDP
			case "icmp":
				protocol = modelpb.Rule_PROTOCOL_ICMP
			default:
				return nil, invalid(op, "not-a-rule", "rule %d has protocol %q, not tcp, udp or icmp", i, rule.Protocol)
			}
			wire.Protocol = &protocol
		}
		for _, port := range rule.Ports {
			if port == 0 {
				return nil, invalid(op, "not-a-rule", "rule %d names port 0, which is not a port", i)
			}
			wire.Ports = append(wire.Ports, &modelpb.PortOrRange{
				PortOrRange: &modelpb.PortOrRange_Port{Port: uint32(port)},
			})
		}
		rules[i] = wire
	}
	return &modelpb.Egress{Egress: &modelpb.Egress_Rules{Rules: &modelpb.Rules{Rules: rules}}}, nil
}

func devicesIn(op string, nets []Net, blocks []Block) ([]*modelpb.Device, error) {
	devices := []*modelpb.Device{}
	seen := map[string]bool{}
	for _, block := range blocks {
		if block.Name == "" || block.Disk == "" {
			return nil, invalid(op, "not-given", "a block needs a name and a disk")
		}
		if seen[block.Name] {
			return nil, invalid(op, "name-twice", "two devices are named %q", block.Name)
		}
		seen[block.Name] = true
		wire := &modelpb.BlockDevice{Name: block.Name, Disk: string(block.Disk)}
		if block.MountAt != "" {
			wire.MountAt = &block.MountAt
		}
		devices = append(devices, &modelpb.Device{Kind: &modelpb.Device_Block{Block: wire}})
	}
	for _, netDevice := range nets {
		if netDevice.Name == "" || netDevice.Network == "" {
			return nil, invalid(op, "not-given", "a net needs a name and a network")
		}
		if seen[netDevice.Name] {
			return nil, invalid(op, "name-twice", "two devices are named %q", netDevice.Name)
		}
		seen[netDevice.Name] = true
		wire := &modelpb.NetDevice{Name: netDevice.Name, Network: string(netDevice.Network)}
		if netDevice.Egress != nil {
			egress, err := egressIn(op, *netDevice.Egress)
			if err != nil {
				return nil, err
			}
			wire.Egress = egress
		}
		devices = append(devices, &modelpb.Device{Kind: &modelpb.Device_Net{Net: wire}})
	}
	return devices, nil
}

// Create makes a machine and answers when virtax has taken it, not when it
// runs. Until waits for that.
func (m *MachineService) Create(ctx context.Context, spec CreateSpec) (*Machine, error) {
	op := "Machine.Create"
	devices, err := devicesIn(op, spec.Nets, spec.Blocks)
	if err != nil {
		return nil, err
	}
	request := &machinepb.CreateRequest{Described: describedIn(spec.Described), Devices: devices}
	switch from := spec.From.(type) {
	case FromOCI:
		if from.Disk == "" {
			return nil, invalid(op, "not-given", "no disk given")
		}
		cpus, memory := from.CPUs, from.Memory
		if cpus == 0 {
			cpus = 1
		}
		if memory == 0 {
			memory = 1 << 30
		}
		inside := &modelpb.Inside{}
		if len(from.Command) > 0 {
			inside.Run = &modelpb.Run{Command: from.Command}
		}
		request.Start = &modelpb.Start{From: &modelpb.Start_Oci{Oci: &modelpb.FromOci{
			Disk:   string(from.Disk),
			Size:   &modelpb.Size{Cpus: cpus, Memory: memory},
			Inside: inside,
		}}}
	case FromPoint:
		if from.Point == "" || from.Disk == "" {
			return nil, invalid(op, "not-given", "a machine from a point needs the point and a copy of its boot disk")
		}
		request.Start = &modelpb.Start{From: &modelpb.Start_Point{Point: &modelpb.FromPoint{
			Point: string(from.Point), Disk: string(from.Disk),
		}}}
	default:
		return nil, invalid(op, "not-given", "no From given: a machine starts from FromOCI or FromPoint")
	}
	var answer *clusterstate.Placed
	err = m.client.call(ctx, op, func(ctx context.Context) error {
		var err error
		answer, err = m.client.machines().Create(ctx, request)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := machineOut(answer)
	return &out, nil
}

// Capture freezes a machine as a point and answers when virtax has taken
// it, with a point that is not ready yet. Point.Ready waits for the point.
func (m *MachineService) Capture(ctx context.Context, id MachineID, d Described) (*Point, error) {
	if err := needID("Machine.Capture", "machine", string(id)); err != nil {
		return nil, err
	}
	var answer *modelpb.Point
	err := m.client.call(ctx, "Machine.Capture", func(ctx context.Context) error {
		var err error
		answer, err = m.client.machines().Capture(ctx, &machinepb.CaptureRequest{
			Machine: string(id), Described: describedIn(d),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := pointOut(answer)
	return &out, nil
}

func (m *MachineService) getPlaced(ctx context.Context, op string, id MachineID) (*clusterstate.Placed, error) {
	var answer *clusterstate.Placed
	err := m.client.call(ctx, op, func(ctx context.Context) error {
		var err error
		answer, err = m.client.machines().Get(ctx, &machinepb.GetRequest{Machine: string(id)})
		return err
	})
	return answer, err
}

// Get answers one machine.
func (m *MachineService) Get(ctx context.Context, id MachineID) (*Machine, error) {
	if err := needID("Machine.Get", "machine", string(id)); err != nil {
		return nil, err
	}
	answer, err := m.getPlaced(ctx, "Machine.Get", id)
	if err != nil {
		return nil, err
	}
	out := machineOut(answer)
	return &out, nil
}

// List answers every machine matching f.
func (m *MachineService) List(ctx context.Context, f Matching) ([]Machine, error) {
	var answer *machinepb.ListAnswer
	err := m.client.call(ctx, "Machine.List", func(ctx context.Context) error {
		var err error
		answer, err = m.client.machines().List(ctx, &machinepb.ListRequest{Matching: matchingIn(f)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]Machine, len(answer.GetMachines()))
	for i, wire := range answer.GetMachines() {
		out[i] = machineOut(wire)
	}
	return out, nil
}

// Stop asks a machine to stop and answers when virtax has taken it. Force
// stops it at once instead of asking what runs inside to end.
func (m *MachineService) Stop(ctx context.Context, id MachineID, force bool) error {
	if err := needID("Machine.Stop", "machine", string(id)); err != nil {
		return err
	}
	return m.client.call(ctx, "Machine.Stop", func(ctx context.Context) error {
		_, err := m.client.machines().Stop(ctx, &machinepb.StopRequest{Machine: string(id), Force: &force})
		return err
	})
}

// Hibernate asks a machine to hibernate and answers when virtax has taken
// it.
func (m *MachineService) Hibernate(ctx context.Context, id MachineID) error {
	if err := needID("Machine.Hibernate", "machine", string(id)); err != nil {
		return err
	}
	return m.client.call(ctx, "Machine.Hibernate", func(ctx context.Context) error {
		_, err := m.client.machines().Hibernate(ctx, &machinepb.HibernateRequest{Machine: string(id)})
		return err
	})
}

// Wake asks a hibernated machine to wake and answers when virtax has taken
// it.
func (m *MachineService) Wake(ctx context.Context, id MachineID) error {
	if err := needID("Machine.Wake", "machine", string(id)); err != nil {
		return err
	}
	return m.client.call(ctx, "Machine.Wake", func(ctx context.Context) error {
		_, err := m.client.machines().Wake(ctx, &machinepb.WakeRequest{Machine: string(id)})
		return err
	})
}

// Remove removes a machine whose wanted phase is stopped or hibernated
// and answers the disks it leaves behind, its boot disk first. The disks
// stay until they are removed. A machine still starting is stopped but
// wanted running, so it is refused until it is wanted stopped.
func (m *MachineService) Remove(ctx context.Context, id MachineID) (left []DiskID, err error) {
	if err := needID("Machine.Remove", "machine", string(id)); err != nil {
		return nil, err
	}
	var answer *machinepb.RemoveAnswer
	err = m.client.call(ctx, "Machine.Remove", func(ctx context.Context) error {
		var err error
		answer, err = m.client.machines().Remove(ctx, &machinepb.RemoveRequest{Machine: string(id)})
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, disk := range answer.GetLeft() {
		left = append(left, DiskID(disk))
	}
	return left, nil
}

// Egress sets what may leave one of a machine's nets and answers the
// machine. Rules not nil sends the rules in order, also when the list is
// empty; otherwise Everything is sent as given. The first match wins, and
// traffic that matches no rule is allowed.
func (m *MachineService) Egress(ctx context.Context, id MachineID, netName string, e Egress) (*Machine, error) {
	op := "Machine.Egress"
	if err := needID(op, "machine", string(id)); err != nil {
		return nil, err
	}
	if netName == "" {
		return nil, invalid(op, "not-given", "no net given")
	}
	egress, err := egressIn(op, e)
	if err != nil {
		return nil, err
	}
	var answer *clusterstate.Placed
	err = m.client.call(ctx, op, func(ctx context.Context) error {
		var err error
		answer, err = m.client.machines().Egress(ctx, &machinepb.EgressRequest{
			Machine: string(id), Net: netName, Egress: egress,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := machineOut(answer)
	return &out, nil
}
