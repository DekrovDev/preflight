package checks

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/DekrovDev/preflight/internal/detect"
)

func TestRunChecksAllCategories(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, "present.txt"), []byte("ok"), 0644); err != nil {
		t.Fatal(err)
	}

	// Open a listener to simulate an occupied port AND a reachable TCP service.
	busyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer busyLn.Close()
	busyPort := busyLn.Addr().(*net.TCPAddr).Port

	// Grab an ephemeral port and close it immediately to get a likely free port.
	freeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freePort := freeLn.Addr().(*net.TCPAddr).Port
	freeLn.Close()

	// Grab another closed port for unreachable service test.
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadPort := deadLn.Addr().(*net.TCPAddr).Port
	deadLn.Close()

	spec := &detect.Spec{
		Tools: map[string]detect.RequirementSource{
			"go":                 {Constraint: ">=1.20.0", Source: "go.mod"},
			"nonexistent_bin_xy": {Constraint: "*", Source: ".preflight.toml"},
		},
		FreePorts: []detect.PortReq{
			{Port: freePort, Source: "test"},
			{Port: busyPort, Source: "test"},
		},
		TCPServices: []detect.ServiceReq{
			{Address: fmt.Sprintf("127.0.0.1:%d", busyPort), Source: "test"},
			{Address: fmt.Sprintf("127.0.0.1:%d", deadPort), Source: "test"},
		},
		RequiredFiles: []detect.FileReq{
			{Path: "present.txt", Source: "test"},
			{Path: "missing.txt", Source: "test"},
		},
	}

	rep, err := Run(tmp, spec)
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if rep.PassCount != 4 || rep.FailCount != 4 {
		t.Fatalf("expected 4 PASS and 4 FAIL, got pass=%d warn=%d fail=%d\nResults: %+v",
			rep.PassCount, rep.WarnCount, rep.FailCount, rep.Results)
	}
	if rep.ExitCode(false) != 1 {
		t.Fatal("expected ExitCode(false) = 1")
	}
}
