package deps

import (
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/asymmetric-effort/zombie/internal/cli"
)

// LocalEnv implements cli.LocalEnvManager by starting and stopping
// service processes using 'go run' on the service entry points.
type LocalEnv struct{}

// NewLocalEnv creates a new LocalEnv manager.
func NewLocalEnv() *LocalEnv { return &LocalEnv{} }

// Start starts the local development environment by launching zombied.
func (l *LocalEnv) Start() error {
	cmd := exec.Command("go", "run", "./cmd/zombied")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("local env start: %w", err)
	}
	return nil
}

// Stop stops the local development environment.
func (l *LocalEnv) Stop() error {
	cmd := exec.Command("pkill", "-f", "zombied")
	_ = cmd.Run()
	return nil
}

// Reset stops services and removes local state.
func (l *LocalEnv) Reset() error {
	if err := l.Stop(); err != nil {
		return err
	}
	if err := os.RemoveAll("/tmp/zombie-local"); err != nil {
		return fmt.Errorf("local env reset: %w", err)
	}
	return nil
}

// Logs shows the local service logs. If follow is true, it tails the
// log file continuously.
func (l *LocalEnv) Logs(follow bool, w io.Writer) error {
	logPath := "/tmp/zombie-local/logs"
	if _, err := os.Stat(logPath); err != nil {
		_, _ = fmt.Fprintln(w, "No local logs found.")
		return nil
	}
	args := []string{logPath}
	if follow {
		args = []string{"-f", logPath}
	}
	cmd := exec.Command("tail", args...)
	cmd.Stdout = w
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// Verify interface compliance at compile time.
var _ cli.LocalEnvManager = (*LocalEnv)(nil)
