package config

import (
	"strings"
	"testing"
)

func TestParseAndRenderRoundTrip(t *testing.T) {
	input := `
# Project preflight config
free_ports = [3000, 8080]
tcp_services = ["127.0.0.1:5432", "localhost:6379"]
required_files = [".env", "config.json"]
required_commands = ["git"]

[tools]
go = ">=1.22"
node = "^20.0.0 || >=22.0.0" # inline comment
`
	cfg, err := Parse([]byte(input))
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(cfg.FreePorts) != 2 || cfg.FreePorts[0] != 3000 || cfg.FreePorts[1] != 8080 {
		t.Fatalf("unexpected FreePorts: %+v", cfg.FreePorts)
	}
	if len(cfg.TCPServices) != 2 {
		t.Fatalf("unexpected TCPServices: %+v", cfg.TCPServices)
	}
	if cfg.Tools["go"] != ">=1.22" || cfg.Tools["git"] != "*" {
		t.Fatalf("unexpected Tools: %+v", cfg.Tools)
	}

	rendered := Render(cfg)
	if !strings.Contains(rendered, `go = ">=1.22"`) || !strings.Contains(rendered, `free_ports = [3000, 8080]`) {
		t.Fatalf("unexpected Render output:\n%s", rendered)
	}

	if _, err := Parse([]byte("bad_line_without_equals")); err == nil {
		t.Fatal("expected error for invalid TOML line")
	}
}
