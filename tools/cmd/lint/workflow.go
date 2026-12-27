package lint

import (
	"io"
	"strings"

	"github.com/rhysd/actionlint"
)

// checkWorkflows validates GitHub workflow files. The YAML checker checks
// them too.
func checkWorkflows(root string, files []string) []Failure {
	var workflows []string
	for _, f := range files {
		if strings.HasPrefix(f, ".github/workflows/") {
			workflows = append(workflows, f)
		}
	}
	return checkEach(root, workflows, validateWorkflow, ".yaml", ".yml")
}

// validateWorkflow checks a workflow file with actionlint: its keys and their
// types, expressions, job dependencies, runners and events. The options leave
// out shellcheck and pyflakes, which would start other programs.
func validateWorkflow(root, rel string) []Failure {
	data, failures := readText(root, rel)
	if failures != nil {
		return failures
	}

	linter, err := actionlint.NewLinter(io.Discard, &actionlint.LinterOptions{})
	if err != nil {
		return []Failure{fileFailure(rel, "actionlint: "+err.Error())}
	}
	problems, err := linter.Lint(rel, data, nil)
	if err != nil {
		return []Failure{fileFailure(rel, "actionlint: "+err.Error())}
	}
	for _, problem := range problems {
		failures = append(failures, Failure{
			File:    rel,
			Line:    max(problem.Line, 1),
			Message: "workflow: " + problem.Message,
		})
	}

	if workflow, _ := actionlint.Parse(data); workflow != nil && workflow.Name == nil {
		failures = append(failures, fileFailure(rel, "workflow has no name"))
	}
	return failures
}

func init() {
	registerChecker("workflow", checkWorkflows)
}
