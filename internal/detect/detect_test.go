package detect

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildSpecAutoAndTomlOverride(t *testing.T) {
	tmp := t.TempDir()
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(tmp, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}

	write("package.json", `{"engines":{"node":">=20.0.0"},"packageManager":"pnpm@9.1.0"}`)
	write("go.mod", "module example.com/app\n\ngo 1.25.0\n")
	write("pyproject.toml", "[project]\nrequires-python = \">=3.11\"\n")
	write("Cargo.toml", "[package]\nrust-version = \"1.80\"\n")
	write("docker-compose.yml", "services:\n  db:\n    image: postgres\n")
	write(".env", "PORT=3000\nDATABASE_URL=postgres://user:pass@localhost:5432/app\nREMOTE_API=https://api.example.com\n")
	write(".preflight.toml", "[tools]\nnode = \">=22.0.0\"\n")

	spec, err := BuildSpec(tmp, true)
	if err != nil {
		t.Fatalf("BuildSpec failed: %v", err)
	}

	if spec.Tools["node"].Constraint != ">=22.0.0" || spec.Tools["node"].Source != ".preflight.toml" {
		t.Errorf("expected .preflight.toml override for node, got %+v", spec.Tools["node"])
	}
	if spec.Tools["pnpm"].Constraint != ">=9.1.0" {
		t.Errorf("expected pnpm >=9.1.0, got %+v", spec.Tools["pnpm"])
	}
	if spec.Tools["go"].Constraint != ">=1.25.0" {
		t.Errorf("expected go >=1.25.0, got %+v", spec.Tools["go"])
	}
	if spec.Tools["python"].Constraint != ">=3.11" {
		t.Errorf("expected python >=3.11, got %+v", spec.Tools["python"])
	}
	if spec.Tools["rustc"].Constraint != ">=1.80" {
		t.Errorf("expected rustc >=1.80, got %+v", spec.Tools["rustc"])
	}
	if spec.Tools["docker"].Constraint != "*" {
		t.Errorf("expected docker *, got %+v", spec.Tools["docker"])
	}
	if len(spec.FreePorts) != 1 || spec.FreePorts[0].Port != 3000 {
		t.Errorf("expected FreePorts [3000], got %+v", spec.FreePorts)
	}
	if len(spec.TCPServices) != 1 || spec.TCPServices[0].Address != "localhost:5432" {
		t.Errorf("expected TCPServices [localhost:5432], got %+v", spec.TCPServices)
	}
}

func TestBuildSpecMissingEnvWhenExampleExists(t *testing.T) {
	tmp := t.TempDir()
	if err := os.WriteFile(filepath.Join(tmp, ".env.example"), []byte("PORT=3000\n"), 0644); err != nil {
		t.Fatal(err)
	}

	spec, err := BuildSpec(tmp, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(spec.RequiredFiles) != 1 || spec.RequiredFiles[0].Path != ".env" {
		t.Fatalf("expected .env in RequiredFiles, got %+v", spec.RequiredFiles)
	}
}
