package yamlschema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIsCamelCase verifies camelCase validation.
func TestIsCamelCase(t *testing.T) {
	valid := []string{"createOrder", "sendReceipt", "nightlyReport", "a", "myFunc123", "dbPassword"}
	for _, s := range valid {
		if !IsCamelCase(s) {
			t.Errorf("expected %q to be camelCase", s)
		}
	}
	invalid := []string{"", "CreateOrder", "create_order", "create-order", "123abc", "create order", "a b"}
	for _, s := range invalid {
		if IsCamelCase(s) {
			t.Errorf("expected %q to NOT be camelCase", s)
		}
	}
}

// TestValidateFunctionNameValid verifies valid names pass.
func TestValidateFunctionNameValid(t *testing.T) {
	failures := validateFunctionName("createOrder", 1, "fn[0]")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateFunctionNameNotCamelCase verifies invalid names fail.
func TestValidateFunctionNameNotCamelCase(t *testing.T) {
	failures := validateFunctionName("Create_Order", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "camelCase") {
			found = true
		}
	}
	if !found {
		t.Error("expected camelCase failure")
	}
}

// TestValidateFunctionNameServiceName verifies service names are rejected.
func TestValidateFunctionNameServiceName(t *testing.T) {
	for _, svc := range ServiceNames {
		failures := validateFunctionName(svc, 1, "fn[0]")
		found := false
		for _, f := range failures {
			if strings.Contains(f.Message, "reserved service name") {
				found = true
			}
		}
		if !found {
			t.Errorf("expected failure for service name %q", svc)
		}
	}
}

// TestValidateSourceExists verifies source path existence check.
func TestValidateSourceExists(t *testing.T) {
	failures := validateSource("/nonexistent/path", "Run", 1, "fn[0]", "/")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "does not exist") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'does not exist' failure")
	}
}

// TestValidateSourceNotDirectory verifies source must be a directory.
func TestValidateSourceNotDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "notadir.go")
	if err := os.WriteFile(file, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateSource(file, "Run", 1, "fn[0]", "/")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "not a directory") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'not a directory' failure")
	}
}

// TestValidateEntryPointCorrect verifies correct entry point signature.
func TestValidateEntryPointCorrect(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder() error {\n\treturn nil\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "CreateOrder", 1, "fn[0]")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestValidateEntryPointNotFound verifies missing entry point.
func TestValidateEntryPointNotFound(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc Other() error { return nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "CreateOrder", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "not found") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'not found' failure")
	}
}

// TestValidateEntryPointWithParams verifies params are rejected.
func TestValidateEntryPointWithParams(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder(x int) error { return nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "CreateOrder", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "no parameters") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'no parameters' failure")
	}
}

// TestValidateEntryPointWrongReturn verifies wrong return type.
func TestValidateEntryPointWrongReturn(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder() string { return \"\" }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "CreateOrder", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "return error") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'return error' failure")
	}
}

// TestValidateEntryPointNoReturn verifies missing return.
func TestValidateEntryPointNoReturn(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "CreateOrder", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "return exactly one") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'return exactly one' failure")
	}
}

// TestValidateEntryPointMultipleReturns verifies multiple returns are rejected.
func TestValidateEntryPointMultipleReturns(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder() (int, error) { return 0, nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "CreateOrder", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "return exactly one") {
			found = true
		}
	}
	if !found {
		t.Error("expected 'return exactly one' failure")
	}
}

// TestCheckNoGoStatement verifies go statement detection.
func TestCheckNoGoStatement(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder() error {\n\tgo func() {}()\n\treturn nil\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkNoGoStatement(dir, 1, "fn[0]")
	if len(failures) == 0 {
		t.Error("expected failure for go statement")
	}
}

// TestCheckNoGoStatementClean verifies clean code passes.
func TestCheckNoGoStatementClean(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package myfunc\n\nfunc CreateOrder() error { return nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkNoGoStatement(dir, 1, "fn[0]")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d", len(failures))
	}
}

// TestCheckNoGoStatementBadParse verifies unparseable files.
func TestCheckNoGoStatementBadParse(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte("not valid go"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := checkNoGoStatement(dir, 1, "fn[0]")
	if failures != nil {
		t.Errorf("expected nil, got %v", failures)
	}
}

// TestValidateEntryPointBadParse verifies unparseable source.
func TestValidateEntryPointBadParse(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte("not go code"), 0o600); err != nil {
		t.Fatal(err)
	}
	failures := validateEntryPoint(dir, "Run", 1, "fn[0]")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "cannot parse") {
			found = true
		}
	}
	if !found {
		t.Error("expected parse error")
	}
}

// TestGoVetRunnerMockSuccess verifies go vet with mock.
func TestGoVetRunnerMockSuccess(t *testing.T) {
	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	GoVetRunner = func(dir string) ([]byte, error) { return nil, nil }
	failures := runGoVetOnSource("/tmp", 1, "fn[0]")
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d", len(failures))
	}
}

// TestGoVetRunnerMockFailure verifies go vet failure.
func TestGoVetRunnerMockFailure(t *testing.T) {
	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	GoVetRunner = func(d string) ([]byte, error) { return []byte("bad thing"), os.ErrNotExist }
	failures := runGoVetOnSource(dir, 1, "fn[0]")
	if len(failures) == 0 {
		t.Error("expected failure")
	}
}

// TestGoVetRunnerMockFailureEmptyOutput verifies go vet failure with empty output.
func TestGoVetRunnerMockFailureEmptyOutput(t *testing.T) {
	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	GoVetRunner = func(d string) ([]byte, error) { return []byte(""), os.ErrNotExist }
	failures := runGoVetOnSource(dir, 1, "fn[0]")
	if len(failures) == 0 {
		t.Error("expected failure")
	}
}

// TestRunGoVetOnSourceNoGoMod verifies go vet is skipped without go.mod.
func TestRunGoVetOnSourceNoGoMod(t *testing.T) {
	dir := t.TempDir()
	failures := runGoVetOnSource(dir, 1, "fn[0]")
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d", len(failures))
	}
}

// TestHasGoMod verifies go.mod detection.
func TestHasGoMod(t *testing.T) {
	dir := t.TempDir()
	if hasGoMod(dir) {
		t.Error("expected no go.mod")
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !hasGoMod(dir) {
		t.Error("expected go.mod")
	}
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !hasGoMod(sub) {
		t.Error("expected go.mod from parent")
	}
}

// TestValidateFunctionsNil verifies nil functions section.
func TestValidateFunctionsNil(t *testing.T) {
	failures := ValidateFunctions(&Node{}, "/tmp")
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d", len(failures))
	}
}

// TestValidateFunctionsWithSource verifies a function with existing source.
func TestValidateFunctionsWithSource(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "fn")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package fn\n\nfunc Run() error { return nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	GoVetRunner = func(d string) ([]byte, error) { return nil, nil }

	root := &Node{Children: []*NamedNode{
		{Key: []byte("functions"), Node: &Node{Items: []*Node{
			{Children: []*NamedNode{
				{Key: []byte("name"), Node: &Node{Value: []byte("myFunc")}},
				{Key: []byte("source"), Node: &Node{Value: []byte("fn")}},
				{Key: []byte("entry_point"), Node: &Node{Value: []byte("Run")}},
				{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
				{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
			}},
		}}},
	}}
	failures := ValidateFunctions(root, dir)
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d: %v", len(failures), failureMessages(failures))
	}
}

// TestValidateFunctionMissingIngress verifies missing ingress.
func TestValidateFunctionMissingIngress(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("myFunc")}},
		{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
	}}
	failures := validateFunction(fn, 0, "/tmp")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "ingress") {
			found = true
		}
	}
	if !found {
		t.Error("expected ingress failure")
	}
}

// TestValidateFunctionMissingEgress verifies missing egress.
func TestValidateFunctionMissingEgress(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("myFunc")}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
	}}
	failures := validateFunction(fn, 0, "/tmp")
	found := false
	for _, f := range failures {
		if strings.Contains(f.Message, "egress") {
			found = true
		}
	}
	if !found {
		t.Error("expected egress failure")
	}
}

// TestValidateSourceRelativePath verifies relative source paths.
func TestValidateSourceRelativePath(t *testing.T) {
	dir := t.TempDir()
	srcDir := filepath.Join(dir, "functions", "my-func")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte("package myfunc\n\nfunc Run() error { return nil }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	orig := GoVetRunner
	defer func() { GoVetRunner = orig }()
	GoVetRunner = func(d string) ([]byte, error) { return nil, nil }
	failures := validateSource("./functions/my-func", "Run", 1, "fn[0]", dir)
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d: %v", len(failures), failureMessages(failures))
	}
}

// TestServiceNamesNotEmpty verifies the service names list.
func TestServiceNamesNotEmpty(t *testing.T) {
	expected := []string{"zombied", "zombie-edge", "zombie-cron", "zombie-cfg", "zombie-hub", "zombie-logs", "zombie-stats"}
	for _, e := range expected {
		found := false
		for _, s := range ServiceNames {
			if s == e {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing service name %q", e)
		}
	}
}

// TestValidateFunctionNoName verifies function with no name.
func TestValidateFunctionNoName(t *testing.T) {
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("source"), Node: &Node{Value: []byte("/nonexistent")}},
		{Key: []byte("entry_point"), Node: &Node{Value: []byte("Run")}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
	}}
	_ = validateFunction(fn, 0, "/tmp")
}

// TestValidateFunctionNoEntryPoint verifies function without entry point.
func TestValidateFunctionNoEntryPoint(t *testing.T) {
	dir := t.TempDir()
	fn := &Node{Children: []*NamedNode{
		{Key: []byte("name"), Node: &Node{Value: []byte("myFunc")}},
		{Key: []byte("source"), Node: &Node{Value: []byte(dir)}},
		{Key: []byte("ingress"), Node: &Node{Value: []byte("disabled")}},
		{Key: []byte("egress"), Node: &Node{Value: []byte("disabled")}},
	}}
	failures := validateFunction(fn, 0, "/tmp")
	if len(failures) != 0 {
		t.Errorf("expected 0, got %d", len(failures))
	}
}

// TestDefaultGoVetRunner verifies the default go vet runner.
func TestDefaultGoVetRunner(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := defaultGoVetRunner(dir)
	// Should succeed with clean code.
	if err != nil {
		t.Errorf("unexpected error: %v, output: %s", err, string(output))
	}
}

// TestRunGoVetOnSourceActualSuccess verifies go vet with real runner on
// clean code.
func TestRunGoVetOnSourceActualSuccess(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test\n\ngo 1.21\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Use the actual go vet runner (not mocked).
	failures := runGoVetOnSource(dir, 1, "fn[0]")
	if len(failures) != 0 {
		t.Errorf("expected 0 failures, got %d: %v", len(failures), failureMessages(failures))
	}
}
