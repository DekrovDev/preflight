package detect

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/DekrovDev/preflight/internal/config"
)

// Spec holds the merged requirements to check, along with where each requirement came from.
type Spec struct {
	Tools         map[string]RequirementSource `json:"tools"`
	FreePorts     []PortReq                    `json:"free_ports"`
	TCPServices   []ServiceReq                 `json:"tcp_services"`
	RequiredFiles []FileReq                    `json:"required_files"`
}

type RequirementSource struct {
	Constraint string
	Source     string
}

type PortReq struct {
	Port   int
	Source string
}

type ServiceReq struct {
	Address string
	Source  string
}

type FileReq struct {
	Path   string
	Source string
}

// BuildSpec gathers auto-detected requirements (if useAuto) and merges .preflight.toml (if present).
func BuildSpec(dir string, useAuto bool) (*Spec, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}

	spec := &Spec{
		Tools: make(map[string]RequirementSource),
	}

	if useAuto {
		detectNode(absDir, spec)
		detectGo(absDir, spec)
		detectPython(absDir, spec)
		detectRust(absDir, spec)
		detectDocker(absDir, spec)
		detectEnv(absDir, spec)
	}

	cfg, err := config.Load(absDir)
	if err != nil {
		return nil, err
	}
	if cfg != nil {
		for tool, constraint := range cfg.Tools {
			spec.Tools[tool] = RequirementSource{Constraint: constraint, Source: ".preflight.toml"}
		}
		for _, p := range cfg.FreePorts {
			spec.FreePorts = appendUniquePort(spec.FreePorts, p, ".preflight.toml")
		}
		for _, s := range cfg.TCPServices {
			spec.TCPServices = appendUniqueService(spec.TCPServices, s, ".preflight.toml")
		}
		for _, f := range cfg.RequiredFiles {
			spec.RequiredFiles = appendUniqueFile(spec.RequiredFiles, f, ".preflight.toml")
		}
	}

	return spec, nil
}

// ToConfig converts a Spec into a serializable Config for `preflight init`.
func (s *Spec) ToConfig() *config.Config {
	cfg := config.NewEmpty()
	for k, v := range s.Tools {
		cfg.Tools[k] = v.Constraint
	}
	for _, p := range s.FreePorts {
		cfg.FreePorts = append(cfg.FreePorts, p.Port)
	}
	sort.Ints(cfg.FreePorts)
	for _, svc := range s.TCPServices {
		cfg.TCPServices = append(cfg.TCPServices, svc.Address)
	}
	sort.Strings(cfg.TCPServices)
	for _, f := range s.RequiredFiles {
		cfg.RequiredFiles = append(cfg.RequiredFiles, f.Path)
	}
	sort.Strings(cfg.RequiredFiles)
	return cfg
}

type pkgJSON struct {
	Engines        map[string]string `json:"engines"`
	PackageManager string            `json:"packageManager"`
}

func detectNode(dir string, spec *Spec) {
	if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		var pkg pkgJSON
		if json.Unmarshal(data, &pkg) == nil {
			if c, ok := pkg.Engines["node"]; ok && strings.TrimSpace(c) != "" {
				spec.Tools["node"] = RequirementSource{Constraint: strings.TrimSpace(c), Source: "package.json"}
			} else {
				spec.Tools["node"] = RequirementSource{Constraint: "*", Source: "package.json"}
			}
			for mgr, c := range pkg.Engines {
				if mgr == "npm" || mgr == "pnpm" || mgr == "yarn" || mgr == "bun" {
					spec.Tools[mgr] = RequirementSource{Constraint: strings.TrimSpace(c), Source: "package.json"}
				}
			}
			if pkg.PackageManager != "" {
				parts := strings.SplitN(pkg.PackageManager, "@", 2)
				mgr := strings.TrimSpace(parts[0])
				if mgr != "" {
					constraint := "*"
					if len(parts) == 2 && parts[1] != "" {
						// Strip possible +sha hash
						ver := strings.SplitN(parts[1], "+", 2)[0]
						constraint = ">=" + ver
					}
					spec.Tools[mgr] = RequirementSource{Constraint: constraint, Source: "package.json#packageManager"}
				}
			}
		}
	}

	for _, name := range []string{".nvmrc", ".node-version"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			v := strings.TrimSpace(string(data))
			if v != "" && !strings.HasPrefix(v, "lts/") {
				spec.Tools["node"] = RequirementSource{Constraint: v, Source: name}
				break
			}
		}
	}
}

var goModRe = regexp.MustCompile(`(?m)^go\s+(\d+\.\d+(?:\.\d+)?)\s*$`)

func detectGo(dir string, spec *Spec) {
	if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
		if m := goModRe.FindSubmatch(data); len(m) == 2 {
			spec.Tools["go"] = RequirementSource{Constraint: ">=" + string(m[1]), Source: "go.mod"}
		} else {
			spec.Tools["go"] = RequirementSource{Constraint: "*", Source: "go.mod"}
		}
	}
}

var pyReqRe = regexp.MustCompile(`(?m)^\s*requires-python\s*=\s*["']([^"']+)["']`)

func detectPython(dir string, spec *Spec) {
	if data, err := os.ReadFile(filepath.Join(dir, "pyproject.toml")); err == nil {
		if m := pyReqRe.FindSubmatch(data); len(m) == 2 {
			spec.Tools["python"] = RequirementSource{Constraint: strings.TrimSpace(string(m[1])), Source: "pyproject.toml"}
		} else {
			spec.Tools["python"] = RequirementSource{Constraint: "*", Source: "pyproject.toml"}
		}
	} else if _, err := os.Stat(filepath.Join(dir, "requirements.txt")); err == nil {
		spec.Tools["python"] = RequirementSource{Constraint: "*", Source: "requirements.txt"}
	}

	if data, err := os.ReadFile(filepath.Join(dir, ".python-version")); err == nil {
		v := strings.TrimSpace(string(data))
		if v != "" {
			spec.Tools["python"] = RequirementSource{Constraint: v, Source: ".python-version"}
		}
	}
}

var cargoRustVerRe = regexp.MustCompile(`(?m)^\s*rust-version\s*=\s*["']([^"']+)["']`)
var rustToolchainRe = regexp.MustCompile(`(?m)^\s*channel\s*=\s*["']([^"']+)["']`)

func detectRust(dir string, spec *Spec) {
	if data, err := os.ReadFile(filepath.Join(dir, "Cargo.toml")); err == nil {
		if m := cargoRustVerRe.FindSubmatch(data); len(m) == 2 {
			spec.Tools["rustc"] = RequirementSource{Constraint: ">=" + string(m[1]), Source: "Cargo.toml"}
		} else {
			spec.Tools["rustc"] = RequirementSource{Constraint: "*", Source: "Cargo.toml"}
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, "rust-toolchain.toml")); err == nil {
		if m := rustToolchainRe.FindSubmatch(data); len(m) == 2 {
			ch := string(m[1])
			if ch != "stable" && ch != "beta" && ch != "nightly" {
				spec.Tools["rustc"] = RequirementSource{Constraint: ch, Source: "rust-toolchain.toml"}
			}
		}
	}
}

func detectDocker(dir string, spec *Spec) {
	candidates := []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"}
	for _, c := range candidates {
		if _, err := os.Stat(filepath.Join(dir, c)); err == nil {
			spec.Tools["docker"] = RequirementSource{Constraint: "*", Source: c}
			return
		}
	}
}

func detectEnv(dir string, spec *Spec) {
	hasExample := false
	for _, ex := range []string{".env.example", ".env.template", ".env.sample"} {
		if _, err := os.Stat(filepath.Join(dir, ex)); err == nil {
			hasExample = true
			break
		}
	}
	envPath := filepath.Join(dir, ".env")
	data, err := os.ReadFile(envPath)
	if err != nil {
		if hasExample {
			spec.RequiredFiles = appendUniqueFile(spec.RequiredFiles, ".env", ".env.example")
		}
		return
	}

	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.IndexByte(line, '=')
		if eq == -1 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.Trim(strings.TrimSpace(line[eq+1:]), `"'`)
		if val == "" {
			continue
		}

		if key == "PORT" || strings.HasSuffix(key, "_PORT") {
			if p, convErr := strconv.Atoi(val); convErr == nil && p > 0 && p <= 65535 && key == "PORT" {
				spec.FreePorts = appendUniquePort(spec.FreePorts, p, ".env")
			}
		}

		if strings.Contains(val, "://") {
			if u, parseErr := url.Parse(val); parseErr == nil {
				host := u.Hostname()
				port := u.Port()
				if (host == "localhost" || host == "127.0.0.1") && port != "" {
					spec.TCPServices = appendUniqueService(spec.TCPServices, host+":"+port, ".env ("+key+")")
				}
			}
		}
	}
}

func appendUniquePort(list []PortReq, port int, src string) []PortReq {
	for _, item := range list {
		if item.Port == port {
			return list
		}
	}
	return append(list, PortReq{Port: port, Source: src})
}

func appendUniqueService(list []ServiceReq, addr, src string) []ServiceReq {
	for _, item := range list {
		if item.Address == addr {
			return list
		}
	}
	return append(list, ServiceReq{Address: addr, Source: src})
}

func appendUniqueFile(list []FileReq, path, src string) []FileReq {
	for _, item := range list {
		if item.Path == path {
			return list
		}
	}
	return append(list, FileReq{Path: path, Source: src})
}
