//go:build ignore

// migrate-config.go converts a legacy OOPS application.yml (Go YAML or Spring Boot YAML)
// into a strict, flat snake_case config.toml.
//
// Usage:
//
//	go run scripts/migrate-config.go config/application.yml
//	go run scripts/migrate-config.go config/application.yml -o config/config.toml
//	go run scripts/migrate-config.go -f docker/application.yml -o docker/config.toml
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wellch4n/oops/internal/config"
)

func usage() {
	fmt.Fprintf(os.Stderr, "Usage: go run scripts/migrate-config.go [flags] <application.yml>\n\n")
	fmt.Fprintf(os.Stderr, "Converts a legacy OOPS application.yml (Go YAML or Spring Boot YAML) to config.toml.\n")
	fmt.Fprintf(os.Stderr, "Environment placeholders (${VAR:default}) are preserved verbatim.\n\n")
	fmt.Fprintf(os.Stderr, "Flags:\n")
	fmt.Fprintf(os.Stderr, "  -o, --output <path>   Write output to file instead of stdout\n")
	fmt.Fprintf(os.Stderr, "  -f, --force           Overwrite output file if it already exists\n")
	fmt.Fprintf(os.Stderr, "  -h, --help            Show this help message\n")
}

func parseArgs(args []string) (inputPath, outputPath string, force bool, err error) {
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			usage()
			os.Exit(0)
		case arg == "-f" || arg == "--force":
			force = true
		case arg == "-o" || arg == "--output":
			if i+1 >= len(args) {
				return "", "", false, fmt.Errorf("flag %s requires a value", arg)
			}
			i++
			outputPath = args[i]
		case strings.HasPrefix(arg, "-o="):
			outputPath = strings.TrimPrefix(arg, "-o=")
		case strings.HasPrefix(arg, "--output="):
			outputPath = strings.TrimPrefix(arg, "--output=")
		case strings.HasPrefix(arg, "-") && arg != "-":
			return "", "", false, fmt.Errorf("unknown flag: %s", arg)
		default:
			positional = append(positional, arg)
		}
	}
	if len(positional) != 1 {
		return "", "", false, fmt.Errorf("expected exactly 1 input YAML file, got %d", len(positional))
	}
	return positional[0], outputPath, force, nil
}

func main() {
	inputPath, outputPath, force, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n\n", err)
		usage()
		os.Exit(2)
	}

	if strings.EqualFold(filepath.Ext(inputPath), ".toml") {
		fmt.Fprintf(os.Stderr, "error: %s is already a TOML file\n", inputPath)
		os.Exit(1)
	}

	raw, err := os.ReadFile(inputPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: read %s: %v\n", inputPath, err)
		os.Exit(1)
	}

	tomlBytes, warnings, err := config.ConvertLegacyYAMLToTOML(raw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	for _, w := range warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}

	if outputPath == "" {
		if _, err := os.Stdout.Write(tomlBytes); err != nil {
			fmt.Fprintf(os.Stderr, "error: write stdout: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if !force {
		if _, err := os.Stat(outputPath); err == nil {
			fmt.Fprintf(os.Stderr, "error: %s already exists (use -f/--force to overwrite)\n", outputPath)
			os.Exit(1)
		}
	}

	if dir := filepath.Dir(outputPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "error: create directory %s: %v\n", dir, err)
			os.Exit(1)
		}
	}
	if err := os.WriteFile(outputPath, tomlBytes, 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "error: write %s: %v\n", outputPath, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", outputPath)
}
