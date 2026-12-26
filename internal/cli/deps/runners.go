package deps

import (
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// ToolLintRunner implements cli.LintRunner by delegating to
// 'go run ./tools lint'.
type ToolLintRunner struct{}

// NewToolLintRunner creates a new ToolLintRunner.
func NewToolLintRunner() *ToolLintRunner { return &ToolLintRunner{} }

// Run executes the project lint tool.
func (r *ToolLintRunner) Run() error {
	return runTool("lint")
}

// Verify interface compliance at compile time.
var _ cli.LintRunner = (*ToolLintRunner)(nil)

// ToolBuildRunner implements cli.BuildRunner by delegating to
// 'go run ./tools build' and generating code.
type ToolBuildRunner struct{}

// NewToolBuildRunner creates a new ToolBuildRunner.
func NewToolBuildRunner() *ToolBuildRunner { return &ToolBuildRunner{} }

// BuildFunction builds a static Go binary for a function.
func (r *ToolBuildRunner) BuildFunction(name []byte, source []byte, entryPoint []byte, protoFile []byte) ([]byte, error) {
	cmd := exec.Command("go", "build", "-o", string(name), string(source))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("build %s: %w", string(name), err)
	}
	return name, nil
}

// GenerateMain generates a main.go file for a function. The source path
// is used to derive the Go import path relative to the module root.
func (r *ToolBuildRunner) GenerateMain(name []byte, entryPoint []byte) ([]byte, error) {
	// The name is the source directory path (e.g., "./functions/create-order").
	// Convert to a Go import path under the module.
	sourcePath := string(name)
	// Read the module path from go.mod.
	modData, err := os.ReadFile("go.mod")
	if err != nil {
		return nil, fmt.Errorf("generate main: read go.mod: %w", err)
	}
	var modulePath string
	for _, line := range strings.Split(string(modData), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			modulePath = strings.TrimPrefix(line, "module ")
			break
		}
	}
	if modulePath == "" {
		return nil, fmt.Errorf("generate main: no module path in go.mod")
	}

	// Convert source path to import path.
	importPath := modulePath + "/" + strings.TrimPrefix(sourcePath, "./")
	// Derive the package name from the last path component.
	parts := strings.Split(importPath, "/")
	pkgName := parts[len(parts)-1]
	// Go package names can't have hyphens — convert to underscores.
	pkgAlias := strings.ReplaceAll(pkgName, "-", "_")

	code := fmt.Sprintf(`package main

import (
	"os"

	%s "%s"
	"github.com/asymmetric-effort/zombie/sdk/runtime"
)

func main() {
	run := runtime.Decorate(%s.%s)
	exitCode, _ := run()
	os.Exit(exitCode)
}
`, pkgAlias, importPath, pkgAlias, string(entryPoint))
	return []byte(code), nil
}

// GenerateTypedCalls generates typed call wrappers from a proto file.
func (r *ToolBuildRunner) GenerateTypedCalls(protoFile []byte) ([]byte, error) {
	if len(protoFile) == 0 {
		return nil, nil
	}
	// Run protoc to generate Go code from the proto file.
	cmd := exec.Command("protoc",
		"--go_out=.", "--go_opt=paths=source_relative",
		"--go-grpc_out=.", "--go-grpc_opt=paths=source_relative",
		string(protoFile),
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("protoc %s: %w", string(protoFile), err)
	}
	return []byte("// generated from " + string(protoFile) + "\n"), nil
}

// Verify interface compliance at compile time.
var _ cli.BuildRunner = (*ToolBuildRunner)(nil)

// ToolTestRunner implements cli.TestRunner by delegating to
// 'go run ./tools test'.
type ToolTestRunner struct{}

// NewToolTestRunner creates a new ToolTestRunner.
func NewToolTestRunner() *ToolTestRunner { return &ToolTestRunner{} }

// RunUnit runs unit tests via the project tools.
func (r *ToolTestRunner) RunUnit() error {
	return runTool("test")
}

// RunE2E runs end-to-end tests via the project tools.
func (r *ToolTestRunner) RunE2E() error {
	return runTool("e2e")
}

// Verify interface compliance at compile time.
var _ cli.TestRunner = (*ToolTestRunner)(nil)

// runTool executes 'go run ./tools <command>' with output connected
// to the current process's stdout and stderr.
func runTool(command string) error {
	cmd := exec.Command("go", "run", "./tools", command)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tools %s: %w", command, err)
	}
	return nil
}
