package checks

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/DekrovDev/preflight/internal/detect"
	"github.com/DekrovDev/preflight/internal/semver"
)

// Status represents the outcome of a single check.
type Status string

const (
	StatusPass Status = "PASS"
	StatusWarn Status = "WARN"
	StatusFail Status = "FAIL"
)

// Result records the outcome of one check.
type Result struct {
	Category string `json:"category"` // "tool", "port", "service", "file"
	Name     string `json:"name"`
	Status   Status `json:"status"`
	Source   string `json:"source"`
	Detail   string `json:"detail"`
}

// Report aggregates all check results for a project.
type Report struct {
	Root       string   `json:"root"`
	DurationMs int64    `json:"duration_ms"`
	PassCount  int      `json:"pass_count"`
	WarnCount  int      `json:"warn_count"`
	FailCount  int      `json:"fail_count"`
	Results    []Result `json:"results"`
}

// Run executes all checks in spec concurrently and returns a sorted Report.
func Run(dir string, spec *detect.Spec) (*Report, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}

	start := time.Now()
	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results = make([]Result, 0)
	)

	addResult := func(r Result) {
		mu.Lock()
		results = append(results, r)
		mu.Unlock()
	}

	for tool, req := range spec.Tools {
		tool, req := tool, req
		wg.Add(1)
		go func() {
			defer wg.Done()
			addResult(checkTool(tool, req))
		}()
	}

	for _, p := range spec.FreePorts {
		p := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			addResult(checkFreePort(p))
		}()
	}

	for _, svc := range spec.TCPServices {
		svc := svc
		wg.Add(1)
		go func() {
			defer wg.Done()
			addResult(checkTCPService(svc))
		}()
	}

	for _, f := range spec.RequiredFiles {
		f := f
		wg.Add(1)
		go func() {
			defer wg.Done()
			addResult(checkFile(absDir, f))
		}()
	}

	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		if results[i].Category == results[j].Category {
			return results[i].Name < results[j].Name
		}
		return results[i].Category < results[j].Category
	})

	rep := &Report{
		Root:       absDir,
		DurationMs: time.Since(start).Milliseconds(),
		Results:    results,
	}
	for _, r := range results {
		switch r.Status {
		case StatusPass:
			rep.PassCount++
		case StatusWarn:
			rep.WarnCount++
		case StatusFail:
			rep.FailCount++
		}
	}
	return rep, nil
}

// ExitCode returns 0 if no failures (or warnings when strict=true).
func (r *Report) ExitCode(strict bool) int {
	if r.FailCount > 0 {
		return 1
	}
	if strict && r.WarnCount > 0 {
		return 1
	}
	return 0
}

func checkTool(name string, req detect.RequirementSource) Result {
	bin := name
	path, err := exec.LookPath(bin)
	if err != nil && name == "python" {
		if p3, err3 := exec.LookPath("python3"); err3 == nil {
			bin = "python3"
			path = p3
			err = nil
		}
	}
	if err != nil {
		return Result{
			Category: "tool",
			Name:     name,
			Status:   StatusFail,
			Source:   req.Source,
			Detail:   fmt.Sprintf("not found in PATH (required: %s)", req.Constraint),
		}
	}

	if req.Constraint == "" || req.Constraint == "*" || req.Constraint == "latest" {
		return Result{
			Category: "tool",
			Name:     name,
			Status:   StatusPass,
			Source:   req.Source,
			Detail:   fmt.Sprintf("found (%s)", filepath.Base(path)),
		}
	}

	verArg := "--version"
	if name == "go" {
		verArg = "version"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	out, runErr := exec.CommandContext(ctx, bin, verArg).CombinedOutput()
	if runErr != nil && len(out) == 0 {
		return Result{
			Category: "tool",
			Name:     name,
			Status:   StatusWarn,
			Source:   req.Source,
			Detail:   fmt.Sprintf("found, but failed to query version: %v", runErr),
		}
	}

	ver, ok := semver.Extract(string(out))
	if !ok {
		return Result{
			Category: "tool",
			Name:     name,
			Status:   StatusWarn,
			Source:   req.Source,
			Detail:   fmt.Sprintf("found, could not parse version from %q", strings.TrimSpace(string(out))),
		}
	}

	matched, satErr := semver.Satisfies(ver, req.Constraint)
	if satErr != nil {
		return Result{
			Category: "tool",
			Name:     name,
			Status:   StatusWarn,
			Source:   req.Source,
			Detail:   fmt.Sprintf("found %s, invalid constraint %q: %v", ver.String(), req.Constraint, satErr),
		}
	}

	if !matched {
		return Result{
			Category: "tool",
			Name:     name,
			Status:   StatusFail,
			Source:   req.Source,
			Detail:   fmt.Sprintf("version %s does not satisfy %s", ver.String(), req.Constraint),
		}
	}

	return Result{
		Category: "tool",
		Name:     name,
		Status:   StatusPass,
		Source:   req.Source,
		Detail:   fmt.Sprintf("%s (satisfies %s)", ver.String(), req.Constraint),
	}
}

func checkFreePort(req detect.PortReq) Result {
	addr := fmt.Sprintf("127.0.0.1:%d", req.Port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return Result{
			Category: "port",
			Name:     fmt.Sprintf(":%d", req.Port),
			Status:   StatusFail,
			Source:   req.Source,
			Detail:   fmt.Sprintf("port %d is already in use", req.Port),
		}
	}
	_ = ln.Close()
	return Result{
		Category: "port",
		Name:     fmt.Sprintf(":%d", req.Port),
		Status:   StatusPass,
		Source:   req.Source,
		Detail:   fmt.Sprintf("port %d is free", req.Port),
	}
}

func checkTCPService(req detect.ServiceReq) Result {
	conn, err := net.DialTimeout("tcp", req.Address, 500*time.Millisecond)
	if err != nil {
		return Result{
			Category: "service",
			Name:     req.Address,
			Status:   StatusFail,
			Source:   req.Source,
			Detail:   fmt.Sprintf("unreachable (%v)", err),
		}
	}
	_ = conn.Close()
	return Result{
		Category: "service",
		Name:     req.Address,
		Status:   StatusPass,
		Source:   req.Source,
		Detail:   "reachable via TCP",
	}
}

func checkFile(dir string, req detect.FileReq) Result {
	full := filepath.Join(dir, req.Path)
	if _, err := os.Stat(full); err != nil {
		return Result{
			Category: "file",
			Name:     req.Path,
			Status:   StatusFail,
			Source:   req.Source,
			Detail:   "missing required file",
		}
	}
	return Result{
		Category: "file",
		Name:     req.Path,
		Status:   StatusPass,
		Source:   req.Source,
		Detail:   "exists",
	}
}
