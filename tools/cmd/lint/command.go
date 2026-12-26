package lint

import (
	"bytes"
	"os/exec"
)

// CmdRunner executes an external command and returns its output and any error.
type CmdRunner func(dir string, name string, args ...string) (stdout []byte, stderr []byte, err error)

// defaultCmdRunner starts the command directly, without a shell.
func defaultCmdRunner(dir string, name string, args ...string) ([]byte, []byte, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	return stdout, stderr.Bytes(), err
}

// LookPathFunc checks whether a program exists in PATH.
type LookPathFunc func(name string) (string, error)

// lookPath finds the programs that the checkers need. Tests replace it.
var lookPath LookPathFunc = exec.LookPath

// requireTools returns a failure for each program that is not installed. A
// check that cannot run is a failure, because its files were not checked. rel
// is a file that needs the programs.
func requireTools(rel string, names ...string) []Failure {
	var failures []Failure
	for _, name := range names {
		if _, err := lookPath(name); err != nil {
			failures = append(failures, fileFailure(rel, "cannot check this type of file: "+err.Error()))
		}
	}
	return failures
}
