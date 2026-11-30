package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/DekrovDev/preflight/internal/checks"
	"github.com/DekrovDev/preflight/internal/config"
	"github.com/DekrovDev/preflight/internal/detect"
)

const version = "0.1.0"

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		return cmdCheck(nil)
	}

	switch args[0] {
	case "check":
		return cmdCheck(args[1:])
	case "init":
		return cmdInit(args[1:])
	case "version", "-v", "--version":
		fmt.Printf("preflight v%s\n", version)
		return 0
	case "help", "-h", "--help":
		printUsage()
		return 0
	default:
		if strings.HasPrefix(args[0], "-") {
			return cmdCheck(args)
		}
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", args[0])
		printUsage()
		return 2
	}
}

func printUsage() {
	fmt.Print(`preflight - Fast local environment & dependency preflight checker

Usage:
  preflight [check] [flags]
  preflight init [--dir .] [--force]
  preflight version

Flags (check):
  --dir <path>  Project directory (default ".")
  --no-auto     Only use .preflight.toml, skip auto-detection
  --strict      Treat warnings as failures (exit 1)
  --json        Output machine-readable JSON
`)
}

func cmdCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	dir := fs.String("dir", ".", "project directory")
	noAuto := fs.Bool("no-auto", false, "disable auto-detection")
	strict := fs.Bool("strict", false, "treat warnings as failures")
	asJSON := fs.Bool("json", false, "output JSON")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true})); err != nil {
		return 2
	}

	spec, err := detect.BuildSpec(*dir, !*noAuto)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	rep, err := checks.Run(*dir, spec)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintf(os.Stderr, "json error: %v\n", err)
			return 1
		}
		return rep.ExitCode(*strict)
	}

	fmt.Printf("preflight (%s) [%dms]\n", rep.Root, rep.DurationMs)
	if len(rep.Results) == 0 {
		fmt.Println("No requirements detected or configured.")
		return 0
	}

	fmt.Println()
	for _, r := range rep.Results {
		fmt.Printf("  %-4s  [%-7s] %-18s %s (from %s)\n",
			r.Status, r.Category, r.Name, r.Detail, r.Source)
	}

	fmt.Printf("\nSummary: %d passed, %d warning(s), %d failed\n",
		rep.PassCount, rep.WarnCount, rep.FailCount)
	return rep.ExitCode(*strict)
}

func cmdInit(args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := fs.String("dir", ".", "project directory")
	force := fs.Bool("force", false, "overwrite existing .preflight.toml")
	if err := fs.Parse(reorderArgs(args, map[string]bool{"dir": true})); err != nil {
		return 2
	}

	absDir, err := filepath.Abs(*dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	outPath := filepath.Join(absDir, ".preflight.toml")
	if !*force {
		if _, err := os.Stat(outPath); err == nil {
			fmt.Fprintf(os.Stderr, "error: %s already exists (use --force to overwrite)\n", outPath)
			return 1
		}
	}

	spec, err := detect.BuildSpec(absDir, true)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	content := config.Render(spec.ToConfig())
	if err := os.WriteFile(outPath, []byte(content), 0644); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		return 1
	}

	fmt.Printf("Generated %s\n", outPath)
	return 0
}

func reorderArgs(args []string, valueFlags map[string]bool) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if !strings.Contains(name, "=") && valueFlags[name] && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}
