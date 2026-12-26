package virtax

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	spb "google.golang.org/genproto/googleapis/rpc/status"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"

	clusterstate "github.com/shellhaki/classfork/sdk/go/internal/pb/cluster"
	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
	diskpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/disk"
	insidepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/inside"
	machinepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/machine"
	networkpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/network"
	pointpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/point"
	modelpb "github.com/shellhaki/classfork/sdk/go/internal/pb/machine"
	rootpb "github.com/shellhaki/classfork/sdk/go/internal/pb/root"
)

// detailError answers a failure the way virtax puts it on the wire: the
// detail itself, not a detail packed inside another one.
func detailError(code codes.Code, message string, detail proto.Message) error {
	packed, err := anypb.New(detail)
	if err != nil {
		panic(err)
	}
	return status.FromProto(&spb.Status{
		Code: int32(code), Message: message, Details: []*anypb.Any{packed},
	}).Err()
}

func typedDetailError(code codes.Code, message, typeName string) error {
	return status.FromProto(&spb.Status{
		Code: int32(code), Message: message,
		Details: []*anypb.Any{{TypeUrl: "type.googleapis.com/" + typeName}},
	}).Err()
}

type fakeKept struct {
	taken chan struct{}
	once  sync.Once
}

type fake struct {
	mu       sync.Mutex
	seq      int
	networks map[string]*modelpb.Network
	disks    map[string]*modelpb.Disk
	points   map[string]*modelpb.Point
	machines map[string]*clusterstate.Placed
	bootDisk map[string]string
	kept     map[string]*fakeKept
	authSeen []string
	requests []string
	egresses []*modelpb.Egress
	watchers []chan *clusterpb.Event
	addr     string
	copies   []Described
	resizes  []Size

	noLeaderLeft   int
	outcomeUnknown bool
	failCopy       bool
	failCreate     bool
	failPointReady bool
	failDiskReady  bool
	forkCalledOff  bool
	onDiskReady    func()
	onEvents       func()
	joinMissing    int
	execTakenNow   int
	execTakenLate  int
	breakEvents    int
	calledOff      bool
	phaseDelay     time.Duration

	copyOutcomeUnknown  bool
	outcomeUnknownLeft  int
	failDiskRemove      int
	failDiskRemoveAfter int
	failGetUnavailable  int
	omitBlocksFromLeft  bool
}

func newFake() *fake {
	return &fake{
		networks: map[string]*modelpb.Network{},
		disks:    map[string]*modelpb.Disk{},
		points:   map[string]*modelpb.Point{},
		machines: map[string]*clusterstate.Placed{},
		bootDisk: map[string]string{},
		kept:     map[string]*fakeKept{},
	}
}

func (f *fake) nextID(prefix string) string {
	f.seq++
	return fmt.Sprintf("%s%04d", prefix, f.seq)
}

func (f *fake) gate(ctx context.Context, op string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, op)
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		f.authSeen = append(f.authSeen, md.Get("authorization")...)
	}
	if f.noLeaderLeft > 0 {
		f.noLeaderLeft--
		return typedDetailError(codes.Unavailable, "no leader", "virtax.cluster.NoLeader")
	}
	if f.outcomeUnknownLeft > 0 {
		f.outcomeUnknownLeft--
		return typedDetailError(codes.Unavailable, "outcome unknown", "virtax.cluster.OutcomeUnknown")
	}
	return nil
}

func (f *fake) emit(event *clusterpb.Event) {
	f.mu.Lock()
	watchers := append([]chan *clusterpb.Event(nil), f.watchers...)
	f.mu.Unlock()
	for _, watcher := range watchers {
		select {
		case watcher <- event:
		default:
		}
	}
}

func clonePlaced(m *clusterstate.Placed) *clusterstate.Placed {
	return proto.Clone(m).(*clusterstate.Placed)
}
func cloneDisk(d *modelpb.Disk) *modelpb.Disk          { return proto.Clone(d).(*modelpb.Disk) }
func clonePoint(p *modelpb.Point) *modelpb.Point       { return proto.Clone(p).(*modelpb.Point) }
func cloneNetwork(n *modelpb.Network) *modelpb.Network { return proto.Clone(n).(*modelpb.Network) }

func describedFields(d *modelpb.Described) (string, map[string]string) {
	if d == nil {
		return "", nil
	}
	return d.GetName(), d.GetLabels().GetLabels()
}

func matches(m *modelpb.Matching, name string, labels map[string]string) bool {
	if m == nil {
		return true
	}
	if m.GetName() != "" && m.GetName() != name {
		return false
	}
	for k, v := range m.GetLabels() {
		if labels[k] != v {
			return false
		}
	}
	return true
}

type fakeNetwork struct {
	networkpb.UnimplementedNetworkServer
	f *fake
}

func (s fakeNetwork) Create(ctx context.Context, req *networkpb.CreateRequest) (*modelpb.Network, error) {
	if err := s.f.gate(ctx, "Network.Create"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	name, labels := describedFields(req.GetDescribed())
	network := &modelpb.Network{Id: s.f.nextID("net_"), Name: name, Labels: labels}
	s.f.networks[network.Id] = network
	return cloneNetwork(network), nil
}

func (s fakeNetwork) List(ctx context.Context, req *networkpb.ListRequest) (*networkpb.ListAnswer, error) {
	if err := s.f.gate(ctx, "Network.List"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	answer := &networkpb.ListAnswer{}
	for _, network := range s.f.networks {
		if matches(req.GetMatching(), network.GetName(), network.GetLabels()) {
			answer.Networks = append(answer.Networks, cloneNetwork(network))
		}
	}
	return answer, nil
}

func (s fakeNetwork) Remove(ctx context.Context, req *networkpb.RemoveRequest) (*networkpb.RemoveAnswer, error) {
	if err := s.f.gate(ctx, "Network.Remove"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if _, ok := s.f.networks[req.GetNetwork()]; !ok {
		return nil, detailError(codes.NotFound, "no such network", &modelpb.NoSuchNetwork{Network: req.GetNetwork()})
	}
	for _, machine := range s.f.machines {
		for _, device := range machine.GetShape().GetDevices() {
			if device.GetNet().GetNetwork() == req.GetNetwork() {
				return nil, detailError(codes.FailedPrecondition, "network in use", &modelpb.NetworkInUse{Network: req.GetNetwork()})
			}
		}
	}
	delete(s.f.networks, req.GetNetwork())
	return &networkpb.RemoveAnswer{Removed: req.GetNetwork()}, nil
}

type fakeDisk struct {
	diskpb.UnimplementedDiskServer
	f *fake
}

func (s fakeDisk) makeDisk(desc *modelpb.Described) *modelpb.Disk {
	name, labels := describedFields(desc)
	disk := &modelpb.Disk{Id: s.f.nextID("dsk_"), Size: 1 << 30, Ready: true, Name: name, Labels: labels}
	s.f.disks[disk.Id] = disk
	return disk
}

func (s fakeDisk) FromImage(ctx context.Context, req *diskpb.FromImageRequest) (*modelpb.Disk, error) {
	if err := s.f.gate(ctx, "Disk.FromImage"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	return cloneDisk(s.makeDisk(req.GetDescribed())), nil
}

func (s fakeDisk) Copy(ctx context.Context, req *diskpb.CopyRequest) (*modelpb.Disk, error) {
	if err := s.f.gate(ctx, "Disk.Copy"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	name, labels := describedFields(req.GetDescribed())
	s.f.copies = append(s.f.copies, Described{Name: name, Labels: labels})
	if s.f.copyOutcomeUnknown {
		return nil, typedDetailError(codes.Unavailable, "outcome unknown", "virtax.cluster.OutcomeUnknown")
	}
	if s.f.failCopy {
		return nil, status.Error(codes.Unavailable, "copy failed")
	}
	if _, ok := s.f.disks[req.GetDisk()]; !ok {
		return nil, detailError(codes.NotFound, "no such disk", &modelpb.NoSuchDisk{Disk: req.GetDisk()})
	}
	return cloneDisk(s.makeDisk(req.GetDescribed())), nil
}

func (s fakeDisk) Ready(ctx context.Context, req *diskpb.ReadyRequest) (*modelpb.Disk, error) {
	return s.get(ctx, "Disk.Ready", req.GetDisk())
}

func (s fakeDisk) Get(ctx context.Context, req *diskpb.GetRequest) (*modelpb.Disk, error) {
	return s.get(ctx, "Disk.Get", req.GetDisk())
}

func (s fakeDisk) get(ctx context.Context, op, id string) (*modelpb.Disk, error) {
	if err := s.f.gate(ctx, op); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if op == "Disk.Ready" && s.f.failDiskReady {
		return nil, status.Error(codes.Unavailable, "disk ready failed")
	}
	if op == "Disk.Ready" && s.f.onDiskReady != nil {
		hook := s.f.onDiskReady
		s.f.onDiskReady = nil
		hook()
	}
	disk, ok := s.f.disks[id]
	if !ok {
		return nil, detailError(codes.NotFound, "no such disk", &modelpb.NoSuchDisk{Disk: id})
	}
	return cloneDisk(disk), nil
}

func (s fakeDisk) Remove(ctx context.Context, req *diskpb.RemoveRequest) (*diskpb.RemoveAnswer, error) {
	if err := s.f.gate(ctx, "Disk.Remove"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if _, ok := s.f.disks[req.GetDisk()]; !ok {
		return nil, detailError(codes.NotFound, "no such disk", &modelpb.NoSuchDisk{Disk: req.GetDisk()})
	}
	if s.f.failDiskRemove > 0 && s.f.failDiskRemoveAfter == 0 {
		s.f.failDiskRemove--
		return nil, status.Error(codes.Unavailable, "disk remove failed")
	}
	if s.f.failDiskRemoveAfter > 0 {
		s.f.failDiskRemoveAfter--
	}
	delete(s.f.disks, req.GetDisk())
	return &diskpb.RemoveAnswer{Removed: req.GetDisk()}, nil
}

type fakePoint struct {
	pointpb.UnimplementedPointServer
	f *fake
}

func (s fakePoint) get(ctx context.Context, op, id string) (*modelpb.Point, error) {
	if err := s.f.gate(ctx, op); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if op == "Point.Ready" && s.f.failPointReady {
		return nil, status.Error(codes.Unavailable, "point ready failed")
	}
	point, ok := s.f.points[id]
	if !ok {
		return nil, detailError(codes.NotFound, "no such point", &modelpb.NoSuchPoint{Point: id})
	}
	return clonePoint(point), nil
}

func (s fakePoint) Get(ctx context.Context, req *pointpb.GetRequest) (*modelpb.Point, error) {
	return s.get(ctx, "Point.Get", req.GetPoint())
}

func (s fakePoint) Ready(ctx context.Context, req *pointpb.ReadyRequest) (*modelpb.Point, error) {
	return s.get(ctx, "Point.Ready", req.GetPoint())
}

func (s fakePoint) List(ctx context.Context, req *pointpb.ListRequest) (*pointpb.ListAnswer, error) {
	if err := s.f.gate(ctx, "Point.List"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	answer := &pointpb.ListAnswer{}
	for _, point := range s.f.points {
		if matches(req.GetMatching(), point.GetName(), point.GetLabels()) {
			answer.Points = append(answer.Points, clonePoint(point))
		}
	}
	return answer, nil
}

func (s fakePoint) Remove(ctx context.Context, req *pointpb.RemoveRequest) (*pointpb.RemoveAnswer, error) {
	if err := s.f.gate(ctx, "Point.Remove"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	if _, ok := s.f.points[req.GetPoint()]; !ok {
		return nil, detailError(codes.NotFound, "no such point", &modelpb.NoSuchPoint{Point: req.GetPoint()})
	}
	delete(s.f.points, req.GetPoint())
	return &pointpb.RemoveAnswer{Removed: req.GetPoint()}, nil
}

type fakeMachine struct {
	machinepb.UnimplementedMachineServer
	f *fake
}

func (s fakeMachine) Create(ctx context.Context, req *machinepb.CreateRequest) (*clusterstate.Placed, error) {
	if err := s.f.gate(ctx, "Machine.Create"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	if s.f.outcomeUnknown {
		s.f.mu.Unlock()
		return nil, typedDetailError(codes.Unavailable, "outcome unknown", "virtax.cluster.OutcomeUnknown")
	}
	if s.f.failCreate {
		s.f.mu.Unlock()
		return nil, status.Error(codes.Unavailable, "create failed")
	}
	name, labels := describedFields(req.GetDescribed())
	machine := &clusterstate.Placed{
		Id:     s.f.nextID("mch_"),
		Phase:  modelpb.Phase_PHASE_RUNNING,
		Wanted: modelpb.Phase_PHASE_RUNNING,
		Name:   name,
		Labels: labels,
		Shape:  &modelpb.Shape{Cpus: 1, Memory: 1 << 30, Devices: req.GetDevices()},
	}
	on := "worker-1"
	machine.On = &on
	switch from := req.GetStart().GetFrom().(type) {
	case *modelpb.Start_Oci:
		s.f.bootDisk[machine.Id] = from.Oci.GetDisk()
		machine.Shape.Cpus = from.Oci.GetSize().GetCpus()
		machine.Shape.Memory = from.Oci.GetSize().GetMemory()
	case *modelpb.Start_Point:
		s.f.bootDisk[machine.Id] = from.Point.GetDisk()
		if s.f.forkCalledOff {
			machine.Phase = modelpb.Phase_PHASE_STOPPED
			machine.Wanted = modelpb.Phase_PHASE_STOPPED
			machine.CalledOff = &clusterstate.LastCalledOff{Why: "the point has failed"}
		}
	}
	for _, device := range req.GetDevices() {
		if device.GetNet() != nil {
			s.f.egresses = append(s.f.egresses, device.GetNet().GetEgress())
		}
	}
	s.f.machines[machine.Id] = machine
	s.f.mu.Unlock()
	return clonePlaced(machine), nil
}

func (s fakeMachine) Get(ctx context.Context, req *machinepb.GetRequest) (*clusterstate.Placed, error) {
	if err := s.f.gate(ctx, "Machine.Get"); err != nil {
		return nil, err
	}
	if req.GetMachine() == "" {
		return nil, detailError(codes.InvalidArgument, "not given", &rootpb.NotGiven{Field: "machine"})
	}
	s.f.mu.Lock()
	if s.f.failGetUnavailable > 0 {
		s.f.failGetUnavailable--
		s.f.mu.Unlock()
		return nil, status.Error(codes.Unavailable, "get unavailable")
	}
	defer s.f.mu.Unlock()
	machine, ok := s.f.machines[req.GetMachine()]
	if !ok {
		return nil, detailError(codes.NotFound, "no such machine", &modelpb.NoSuchMachine{Machine: req.GetMachine()})
	}
	if s.f.calledOff {
		machine.Wanted = modelpb.Phase_PHASE_STOPPED
		machine.CalledOff = &clusterstate.LastCalledOff{Why: "the worker said no"}
	}
	return clonePlaced(machine), nil
}

func (s fakeMachine) List(ctx context.Context, req *machinepb.ListRequest) (*machinepb.ListAnswer, error) {
	if err := s.f.gate(ctx, "Machine.List"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	answer := &machinepb.ListAnswer{}
	for _, machine := range s.f.machines {
		if matches(req.GetMatching(), machine.GetName(), machine.GetLabels()) {
			answer.Machines = append(answer.Machines, clonePlaced(machine))
		}
	}
	return answer, nil
}

func (s fakeMachine) phase(ctx context.Context, op, id string, phase modelpb.Phase) (*clusterstate.Wanted, error) {
	if err := s.f.gate(ctx, op); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	machine, ok := s.f.machines[id]
	if !ok {
		s.f.mu.Unlock()
		return nil, detailError(codes.NotFound, "no such machine", &modelpb.NoSuchMachine{Machine: id})
	}
	machine.Wanted = phase
	delay := s.f.phaseDelay
	if delay == 0 {
		machine.Phase = phase
	}
	s.f.mu.Unlock()
	if delay > 0 {
		go func() {
			time.Sleep(delay)
			s.f.mu.Lock()
			if current, ok := s.f.machines[id]; ok {
				current.Phase = phase
			}
			s.f.mu.Unlock()
			s.f.emit(&clusterpb.Event{What: &clusterpb.Event_MachinePhase{MachinePhase: &clusterpb.MachinePhase{Machine: id, To: phase}}})
		}()
	} else {
		s.f.emit(&clusterpb.Event{What: &clusterpb.Event_MachinePhase{MachinePhase: &clusterpb.MachinePhase{Machine: id, To: phase}}})
	}
	return &clusterstate.Wanted{}, nil
}

func (s fakeMachine) Stop(ctx context.Context, req *machinepb.StopRequest) (*clusterstate.Wanted, error) {
	return s.phase(ctx, "Machine.Stop", req.GetMachine(), modelpb.Phase_PHASE_STOPPED)
}

func (s fakeMachine) Hibernate(ctx context.Context, req *machinepb.HibernateRequest) (*clusterstate.Wanted, error) {
	return s.phase(ctx, "Machine.Hibernate", req.GetMachine(), modelpb.Phase_PHASE_HIBERNATED)
}

func (s fakeMachine) Wake(ctx context.Context, req *machinepb.WakeRequest) (*clusterstate.Wanted, error) {
	return s.phase(ctx, "Machine.Wake", req.GetMachine(), modelpb.Phase_PHASE_RUNNING)
}

func (s fakeMachine) Capture(ctx context.Context, req *machinepb.CaptureRequest) (*modelpb.Point, error) {
	if err := s.f.gate(ctx, "Machine.Capture"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	machine, ok := s.f.machines[req.GetMachine()]
	if !ok {
		return nil, detailError(codes.NotFound, "no such machine", &modelpb.NoSuchMachine{Machine: req.GetMachine()})
	}
	name, labels := describedFields(req.GetDescribed())
	point := &modelpb.Point{
		Id: s.f.nextID("pnt_"), Of: machine.GetId(), Ready: true, Name: name, Labels: labels,
		Disks: []*modelpb.PointDisk{{Name: "boot", Disk: s.f.bootDisk[machine.GetId()]}},
	}
	for _, device := range machine.GetShape().GetDevices() {
		if device.GetBlock() != nil {
			point.Disks = append(point.Disks, &modelpb.PointDisk{Name: device.GetBlock().GetName(), Disk: device.GetBlock().GetDisk()})
		}
	}
	s.f.points[point.Id] = point
	return clonePoint(point), nil
}

func (s fakeMachine) Remove(ctx context.Context, req *machinepb.RemoveRequest) (*machinepb.RemoveAnswer, error) {
	if err := s.f.gate(ctx, "Machine.Remove"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	machine, ok := s.f.machines[req.GetMachine()]
	if !ok {
		s.f.mu.Unlock()
		return nil, detailError(codes.NotFound, "no such machine", &modelpb.NoSuchMachine{Machine: req.GetMachine()})
	}
	if machine.GetPhase() == modelpb.Phase_PHASE_RUNNING {
		phase := machine.GetPhase()
		s.f.mu.Unlock()
		return nil, detailError(codes.FailedPrecondition, "wrong phase", &modelpb.WrongPhase{Phase: phase})
	}
	left := []string{s.f.bootDisk[machine.GetId()]}
	if !s.f.omitBlocksFromLeft {
		for _, device := range machine.GetShape().GetDevices() {
			if device.GetBlock() != nil {
				left = append(left, device.GetBlock().GetDisk())
			}
		}
	}
	delete(s.f.machines, machine.GetId())
	s.f.mu.Unlock()
	s.f.emit(&clusterpb.Event{What: &clusterpb.Event_MachineRemoved{MachineRemoved: &clusterpb.MachineRemoved{Machine: req.GetMachine()}}})
	return &machinepb.RemoveAnswer{Removed: req.GetMachine(), Left: left}, nil
}

func (s fakeMachine) Egress(ctx context.Context, req *machinepb.EgressRequest) (*clusterstate.Placed, error) {
	if err := s.f.gate(ctx, "Machine.Egress"); err != nil {
		return nil, err
	}
	s.f.mu.Lock()
	defer s.f.mu.Unlock()
	machine, ok := s.f.machines[req.GetMachine()]
	if !ok {
		return nil, detailError(codes.NotFound, "no such machine", &modelpb.NoSuchMachine{Machine: req.GetMachine()})
	}
	s.f.egresses = append(s.f.egresses, req.GetEgress())
	return clonePlaced(machine), nil
}

type fakeCluster struct {
	clusterpb.UnimplementedClusterServer
	f *fake
}

func (s fakeCluster) Nodes(ctx context.Context, req *clusterpb.NodesRequest) (*clusterpb.NodesAnswer, error) {
	if err := s.f.gate(ctx, "Cluster.Nodes"); err != nil {
		return nil, err
	}
	total, given, inUse := uint64(64<<30), uint64(32<<30), uint64(16<<30)
	return &clusterpb.NodesAnswer{
		Controls: []*clusterstate.Control{{Name: "control-1", MemoryTotal: &total}},
		Members: []*clusterstate.Member{
			{Node: &clusterstate.Learner{Kind: &clusterstate.Learner_Worker{Worker: &clusterstate.Worker{Name: "worker-1"}}},
				MemoryTotal: &total, MemoryGiven: &given, MemoryInUse: &inUse},
			{Node: &clusterstate.Learner{Kind: &clusterstate.Learner_Worker{Worker: &clusterstate.Worker{Name: "worker-2"}}}},
		},
	}, nil
}

func (s fakeCluster) Events(req *clusterpb.EventsRequest, stream grpc.ServerStreamingServer[clusterpb.Event]) error {
	s.f.mu.Lock()
	if s.f.onEvents != nil {
		hook := s.f.onEvents
		s.f.onEvents = nil
		s.f.mu.Unlock()
		hook()
		s.f.mu.Lock()
	}
	s.f.mu.Unlock()
	if md, ok := metadata.FromIncomingContext(stream.Context()); ok {
		s.f.mu.Lock()
		s.f.authSeen = append(s.f.authSeen, md.Get("authorization")...)
		s.f.mu.Unlock()
	}
	s.f.mu.Lock()
	if s.f.breakEvents > 0 {
		s.f.breakEvents--
		s.f.mu.Unlock()
		return status.Error(codes.Unavailable, "stream broke")
	}
	_ = stream.SendHeader(metadata.Pairs("x-fake", "1"))
	watcher := make(chan *clusterpb.Event, 16)
	s.f.watchers = append(s.f.watchers, watcher)
	s.f.mu.Unlock()
	defer func() {
		s.f.mu.Lock()
		for i, other := range s.f.watchers {
			if other == watcher {
				s.f.watchers = append(s.f.watchers[:i], s.f.watchers[i+1:]...)
			}
		}
		s.f.mu.Unlock()
	}()
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case event := <-watcher:
			if err := stream.Send(event); err != nil {
				return err
			}
		}
	}
}

type fakeInside struct {
	insidepb.UnimplementedInsideServer
	f *fake
}

func (s fakeInside) Exec(stream grpc.BidiStreamingServer[insidepb.ExecRequest, insidepb.Written]) error {
	s.f.mu.Lock()
	if s.f.execTakenNow > 0 {
		s.f.execTakenNow--
		s.f.mu.Unlock()
		// Refused before the start message is read, so the client's
		// Send of it fails and the real error is on the stream.
		return detailError(codes.FailedPrecondition, "exec name taken", &insidepb.ExecNameTaken{Exec: "shell-1"})
	}
	s.f.mu.Unlock()
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	start := first.GetStart()
	if start == nil {
		return status.Error(codes.InvalidArgument, "no start")
	}
	if md, ok := metadata.FromIncomingContext(stream.Context()); ok {
		s.f.mu.Lock()
		s.f.authSeen = append(s.f.authSeen, md.Get("authorization")...)
		s.f.mu.Unlock()
	}
	exec := start.GetExec()
	s.f.mu.Lock()
	if s.f.execTakenLate > 0 {
		s.f.execTakenLate--
		s.f.mu.Unlock()
		// Refused after the start message was taken, so the client
		// learns of it only on the first read.
		time.Sleep(50 * time.Millisecond)
		return detailError(codes.FailedPrecondition, "exec name taken", &insidepb.ExecNameTaken{Exec: exec.GetAs()})
	}
	s.f.mu.Unlock()
	var kept *fakeKept
	if exec.GetKeep() {
		s.f.mu.Lock()
		if _, exists := s.f.kept[exec.GetAs()]; exists {
			s.f.mu.Unlock()
			return detailError(codes.FailedPrecondition, "exec name taken", &insidepb.ExecNameTaken{Exec: exec.GetAs()})
		}
		kept = &fakeKept{taken: make(chan struct{})}
		s.f.kept[exec.GetAs()] = kept
		s.f.mu.Unlock()
	}
	if exec.GetTerminal() == nil {
		out := strings.Join(exec.GetCommand(), " ") + "\n"
		_ = stream.Send(&insidepb.Written{Written: &insidepb.Written_Output{Output: []byte(out)}})
		// Drain input until end or the caller goes away.
		for {
			req, err := stream.Recv()
			if err != nil {
				return nil
			}
			if req.GetTyped().GetEnd() {
				break
			}
		}
		return stream.Send(&insidepb.Written{Written: &insidepb.Written_Exited{Exited: &insidepb.Exited{
			Exited: &insidepb.Exited_Code{Code: 0},
		}}})
	}
	return s.shell(stream.Recv, stream.Send, kept)
}

func (s fakeInside) shell(
	recv func() (*insidepb.ExecRequest, error),
	send func(*insidepb.Written) error,
	kept *fakeKept,
) error {
	type result struct {
		req *insidepb.ExecRequest
		err error
	}
	results := make(chan result, 1)
	go func() {
		for {
			req, err := recv()
			results <- result{req, err}
			if err != nil {
				return
			}
		}
	}()
	var line strings.Builder
	for {
		var taken <-chan struct{}
		if kept != nil {
			taken = kept.taken
		}
		select {
		case <-taken:
			return send(&insidepb.Written{Written: &insidepb.Written_Taken{Taken: &insidepb.Taken{}}})
		case got := <-results:
			if got.err != nil {
				return nil
			}
			typed := got.req.GetTyped()
			if resize := typed.GetResize(); resize != nil {
				s.f.mu.Lock()
				s.f.resizes = append(s.f.resizes, Size{Columns: resize.GetColumns(), Rows: resize.GetRows()})
				s.f.mu.Unlock()
			}
			if typed.GetEnd() {
				return send(&insidepb.Written{Written: &insidepb.Written_Exited{Exited: &insidepb.Exited{
					Exited: &insidepb.Exited_Code{Code: 0},
				}}})
			}
			line.Write(typed.GetBytes())
			for strings.Contains(line.String(), "\n") {
				text, rest, _ := strings.Cut(line.String(), "\n")
				line.Reset()
				line.WriteString(rest)
				text = strings.TrimSpace(text)
				if text == "exit" {
					return send(&insidepb.Written{Written: &insidepb.Written_Exited{Exited: &insidepb.Exited{
						Exited: &insidepb.Exited_Code{Code: 0},
					}}})
				}
				if echo, ok := strings.CutPrefix(text, "echo "); ok {
					_ = send(&insidepb.Written{Written: &insidepb.Written_Output{Output: []byte(echo + "\n")}})
				}
			}
		}
	}
}

func (s fakeInside) Join(stream grpc.BidiStreamingServer[insidepb.JoinRequest, insidepb.Written]) error {
	first, err := stream.Recv()
	if err != nil {
		return err
	}
	name := first.GetStart().GetExec()
	s.f.mu.Lock()
	if s.f.joinMissing > 0 {
		s.f.joinMissing--
		s.f.mu.Unlock()
		return detailError(codes.NotFound, "no such exec", &insidepb.NoSuchExec{Exec: name})
	}
	kept, exists := s.f.kept[name]
	s.f.mu.Unlock()
	if !exists {
		return detailError(codes.NotFound, "no such exec", &insidepb.NoSuchExec{Exec: name})
	}
	kept.once.Do(func() { close(kept.taken) })
	// The joining caller gets a shell of its own in the fake.
	recv := func() (*insidepb.ExecRequest, error) {
		req, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		return &insidepb.ExecRequest{Request: &insidepb.ExecRequest_Typed{Typed: req.GetTyped()}}, nil
	}
	return s.shell(recv, stream.Send, nil)
}

func startFake(t *testing.T) (*fake, *Client) {
	t.Helper()
	state := newFake()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := grpc.NewServer()
	networkpb.RegisterNetworkServer(server, fakeNetwork{f: state})
	diskpb.RegisterDiskServer(server, fakeDisk{f: state})
	pointpb.RegisterPointServer(server, fakePoint{f: state})
	machinepb.RegisterMachineServer(server, fakeMachine{f: state})
	clusterpb.RegisterClusterServer(server, fakeCluster{f: state})
	insidepb.RegisterInsideServer(server, fakeInside{f: state})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	port := listener.Addr().(*net.TCPAddr).Port
	state.addr = listener.Addr().String()
	client, err := Connect(context.Background(), Options{Endpoint: "127.0.0.1", APIKey: "test-key", port: port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return state, client
}

// startRealFake runs virtax's fake control server from the npm package.
func startRealFake(t *testing.T) *Client {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Fatal("node is needed for virtax's fake control server: install Node 22 or later")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	dir := filepath.Join("internal", "faketest")
	cmd := exec.Command("node", "server.mjs")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PORT="+strconv.Itoa(port))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Signal(os.Interrupt)
		_ = cmd.Wait()
	})
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(line, "listening") {
		t.Fatalf("fake server did not start: %q %v", line, err)
	}
	client, err := Connect(context.Background(), Options{Endpoint: "127.0.0.1", port: port})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

var _ = io.EOF

func runGo(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	return string(out), err
}
