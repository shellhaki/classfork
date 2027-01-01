package virtax

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	clusterpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/cluster"
	diskpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/disk"
	insidepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/inside"
	machinepb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/machine"
	networkpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/network"
	pointpb "github.com/shellhaki/classfork/sdk/go/internal/pb/control/point"
)

// covered lists the operations this SDK calls, by service. notCovered lists
// the rest on purpose. Test 15: every operation of the six services is in
// exactly one of the two, so regenerating against a virtax that added an
// operation fails here and names it.
var covered = map[string][]string{
	"Machine": {"Create", "Get", "List", "Remove", "Stop", "Hibernate", "Wake", "Capture", "Egress"},
	"Inside":  {"Exec", "Join"},
	"Disk":    {"FromImage", "Copy", "Get", "Ready", "Remove"},
	"Point":   {"Get", "List", "Ready", "Remove"},
	"Network": {"Create", "List", "Remove"},
	"Cluster": {"Nodes", "Events"},
}

var notCovered = map[string][]string{
	"Machine": {"Update", "Start", "Pause", "Resume", "Move", "Back", "Resize", "Plug", "Unplug", "Names", "Console", "Moving"},
	"Inside":  {"Tunnel", "Logs", "Call", "Environment", "Services"},
	"Disk":    {"Create", "FromUrl", "Grow", "List", "Update", "Pin", "Unpin"},
	"Point":   {"Update", "Pin", "Unpin"},
	"Network": {"Get", "Update"},
	"Cluster": {"Join", "Drain", "Exclude", "Include", "Leave", "Node", "Undrain", "Leadership", "Version", "Pool", "Totals"},
}

func TestCoverage(t *testing.T) {
	files := []protoreflect.FileDescriptor{
		machinepb.File_virtax_control_machine_proto,
		insidepb.File_virtax_control_inside_proto,
		diskpb.File_virtax_control_disk_proto,
		pointpb.File_virtax_control_point_proto,
		networkpb.File_virtax_control_network_proto,
		clusterpb.File_virtax_control_cluster_proto,
	}
	for _, file := range files {
		services := file.Services()
		for i := range services.Len() {
			service := services.Get(i)
			name := string(service.Name())
			listed := map[string]int{}
			for _, op := range covered[name] {
				listed[op]++
			}
			for _, op := range notCovered[name] {
				listed[op]++
			}
			methods := service.Methods()
			for j := range methods.Len() {
				op := string(methods.Get(j).Name())
				if listed[op] != 1 {
					t.Errorf("%s.%s is listed %d times in covered/notCovered; add it to one", name, op, listed[op])
				}
				delete(listed, op)
			}
			for op := range listed {
				t.Errorf("%s.%s is listed but no longer in the API", name, op)
			}
		}
	}
}

// Test 15: every Go block in the README compiles, and the README and tests
// agree with generate on the virtax version.
func TestReadmeCompiles(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := []string{}
	rest := string(readme)
	for {
		start := strings.Index(rest, "```go\n")
		if start < 0 {
			break
		}
		rest = rest[start+len("```go\n"):]
		end := strings.Index(rest, "\n```")
		if end < 0 {
			t.Fatal("unclosed go block in README")
		}
		blocks = append(blocks, rest[:end])
		rest = rest[end:]
	}
	if len(blocks) == 0 {
		t.Fatal("README has no Go blocks")
	}
	for i, block := range blocks {
		if !strings.Contains(block, "package ") {
			block = "package main\n\nimport virtax \"github.com/shellhaki/classfork/sdk/go\"\n\nvar _ = virtax.Connect\n\nfunc example() {\n" + block + "\n}\n"
		}
		dir := t.TempDir()
		if err := os.WriteFile(dir+"/main.go", []byte(block), 0o644); err != nil {
			t.Fatal(err)
		}
		here, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		mod := "module readmeexample\n\ngo 1.27.0\n\nrequire github.com/shellhaki/classfork/sdk/go v0.1.0\n\nreplace github.com/shellhaki/classfork/sdk/go => " + strconv.Quote(here) + "\n"
		if err := os.WriteFile(dir+"/go.mod", []byte(mod), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := runGo(t, dir, "mod", "tidy"); err != nil {
			t.Fatalf("README go block %d tidy: %s", i, out)
		}
		out, err := runGo(t, dir, "vet", "./...")
		if err != nil {
			t.Fatalf("README go block %d does not compile:\n%s\n%s", i, block, out)
		}
	}
	generate, err := os.ReadFile("generate")
	if err != nil {
		t.Fatal(err)
	}
	version := ""
	for _, line := range strings.Split(string(generate), "\n") {
		if strings.HasPrefix(line, "VERSION=") {
			version = strings.TrimPrefix(line, "VERSION=")
		}
	}
	if version == "" || !strings.Contains(string(readme), version) {
		t.Fatalf("README does not name the virtax version %q from generate", version)
	}
	pkg, err := os.ReadFile("internal/faketest/package.json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pkg), `"`+version+`"`) {
		t.Fatalf("faketest does not pin virtax %s", version)
	}
	names := []string{}
	for service := range covered {
		names = append(names, service)
	}
	sort.Strings(names)
}
