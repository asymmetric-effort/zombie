package yamlschema

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode"
)

// ServiceNames are reserved names that cannot be used as function
// logical names.
var ServiceNames = []string{
	"zombied",
	"zombie-edge",
	"zombie-cron",
	"zombie-cfg",
	"zombie-hub",
	"zombie-logs",
	"zombie-stats",
}

// ValidateFunctions checks all function entries in the parsed tree.
// baseDir is the directory that source paths are relative to.
func ValidateFunctions(root *Node, baseDir string) []Failure {
	functions := root.Get("functions")
	if functions == nil {
		return nil
	}

	var failures []Failure
	for idx, item := range functions.Items {
		failures = append(failures, validateFunction(item, idx, baseDir)...)
	}
	return failures
}

// validateFunction validates a single function entry.
func validateFunction(fn *Node, idx int, baseDir string) []Failure {
	var failures []Failure
	prefix := fmt.Sprintf("functions[%d]", idx)

	name := fn.GetValue("name")
	if name != "" {
		failures = append(failures, validateFunctionName(name, fn.Get("name").Line, prefix)...)
	}

	source := fn.GetValue("source")
	entryPoint := fn.GetValue("entry_point")

	if source != "" {
		failures = append(failures, validateSource(source, entryPoint, fn.Line, prefix, baseDir)...)
	}

	// Every function must have both ingress and egress.
	if fn.Get("ingress") == nil {
		failures = append(failures, Failure{
			Line:    fn.Line,
			Message: fmt.Sprintf("%s: missing required section: ingress", prefix),
		})
	}
	if fn.Get("egress") == nil {
		failures = append(failures, Failure{
			Line:    fn.Line,
			Message: fmt.Sprintf("%s: missing required section: egress", prefix),
		})
	}

	return failures
}

// validateFunctionName checks that a function name is a single
// camelCase identifier and not a reserved service name.
func validateFunctionName(name string, line int, prefix string) []Failure {
	var failures []Failure

	if !IsCamelCase(name) {
		failures = append(failures, Failure{
			Line:    line,
			Message: fmt.Sprintf("%s: name %q is not a valid camelCase identifier", prefix, name),
		})
	}

	for _, svc := range ServiceNames {
		if name == svc {
			failures = append(failures, Failure{
				Line:    line,
				Message: fmt.Sprintf("%s: name %q is a reserved service name", prefix, name),
			})
			break
		}
	}

	return failures
}

// IsCamelCase checks whether s is a valid camelCase identifier: starts
// with a lowercase ASCII letter, contains only ASCII letters and
// digits, has no underscores or hyphens, and is a single word.
func IsCamelCase(s string) bool {
	if len(s) == 0 {
		return false
	}
	first := rune(s[0])
	if !unicode.IsLower(first) || !unicode.IsLetter(first) {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// validateSource checks that the source path exists, the entry point
// function has the correct signature (no params, returns error), that
// the code has no go statement, and passes go vet.
func validateSource(source, entryPoint string, line int, prefix, baseDir string) []Failure {
	var failures []Failure

	fullPath := source
	if !filepath.IsAbs(source) {
		fullPath = filepath.Join(baseDir, source)
	}

	info, err := os.Stat(fullPath)
	if err != nil {
		failures = append(failures, Failure{
			Line:    line,
			Message: fmt.Sprintf("%s: source path does not exist: %s", prefix, source),
		})
		return failures
	}
	if !info.IsDir() {
		failures = append(failures, Failure{
			Line:    line,
			Message: fmt.Sprintf("%s: source path is not a directory: %s", prefix, source),
		})
		return failures
	}

	if entryPoint != "" {
		failures = append(failures, validateEntryPoint(fullPath, entryPoint, line, prefix)...)
		failures = append(failures, checkNoGoStatement(fullPath, line, prefix)...)
		failures = append(failures, runGoVetOnSource(fullPath, line, prefix)...)
	}

	return failures
}

// validateEntryPoint checks that the entry point function exists and
// has the correct signature: no parameters, returns error.
func validateEntryPoint(dir, entryPoint string, line int, prefix string) []Failure {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, nil, 0)
	if err != nil {
		return []Failure{{
			Line:    line,
			Message: fmt.Sprintf("%s: cannot parse source: %s", prefix, err),
		}}
	}

	for _, pkg := range pkgs {
		for _, file := range pkg.Files {
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != entryPoint {
					continue
				}
				return checkFuncSignature(fn, entryPoint, line, prefix)
			}
		}
	}

	return []Failure{{
		Line:    line,
		Message: fmt.Sprintf("%s: entry point function %q not found in source", prefix, entryPoint),
	}}
}

// checkFuncSignature verifies a function has no parameters and returns
// only error.
func checkFuncSignature(fn *ast.FuncDecl, name string, line int, prefix string) []Failure {
	var failures []Failure

	if fn.Type.Params != nil && len(fn.Type.Params.List) > 0 {
		failures = append(failures, Failure{
			Line:    line,
			Message: fmt.Sprintf("%s: entry point %q must have no parameters", prefix, name),
		})
	}

	if fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
		failures = append(failures, Failure{
			Line:    line,
			Message: fmt.Sprintf("%s: entry point %q must return exactly one value (error)", prefix, name),
		})
		return failures
	}

	result := fn.Type.Results.List[0]
	ident, ok := result.Type.(*ast.Ident)
	if !ok || ident.Name != "error" {
		failures = append(failures, Failure{
			Line:    line,
			Message: fmt.Sprintf("%s: entry point %q must return error", prefix, name),
		})
	}

	return failures
}

// checkNoGoStatement scans Go source files for 'go' statements
// (goroutine launches).
func checkNoGoStatement(dir string, line int, prefix string) []Failure {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, dir, nil, 0)
	if err != nil {
		return nil
	}

	var failures []Failure
	for _, pkg := range pkgs {
		for fileName, file := range pkg.Files {
			ast.Inspect(file, func(n ast.Node) bool {
				if _, ok := n.(*ast.GoStmt); ok {
					pos := fset.Position(n.Pos())
					failures = append(failures, Failure{
						Line:    line,
						Message: fmt.Sprintf("%s: go statement not allowed in function code (%s:%d)", prefix, filepath.Base(fileName), pos.Line),
					})
				}
				return true
			})
		}
	}
	return failures
}

// GoVetRunner is a function variable for running go vet, allowing
// tests to mock it.
var GoVetRunner = defaultGoVetRunner

// defaultGoVetRunner runs go vet on the given directory.
func defaultGoVetRunner(dir string) ([]byte, error) {
	cmd := exec.Command("go", "vet", "./...")
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	return output, err
}

// runGoVetOnSource runs go vet on the function source directory.
func runGoVetOnSource(dir string, line int, prefix string) []Failure {
	if !hasGoMod(dir) {
		return nil
	}

	output, err := GoVetRunner(dir)
	if err != nil {
		outStr := strings.TrimSpace(string(output))
		if outStr != "" {
			return []Failure{{
				Line:    line,
				Message: fmt.Sprintf("%s: go vet failed: %s", prefix, outStr),
			}}
		}
		return []Failure{{
			Line:    line,
			Message: fmt.Sprintf("%s: go vet failed: %s", prefix, err),
		}}
	}
	return nil
}

// hasGoMod checks whether a go.mod file exists in the directory or
// any ancestor up to the filesystem root.
func hasGoMod(dir string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}
