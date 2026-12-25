package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var ErrApplyLogsCluster = errors.New("apply logs: failed to get history")

func newApplyLogsCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "logs",
		Short: "Show the apply history",
		Long:  `Returns the apply history from zombie-cfg.`,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runApplyLogs(deps)
		},
	}
}

func runApplyLogs(deps *Deps) error {
	records, err := deps.Cluster.GetApplyHistory()
	if err != nil {
		return fmt.Errorf("%w: %v", ErrApplyLogsCluster, err)
	}
	if len(records) == 0 {
		_, _ = fmt.Fprintln(deps.Stdout, "No apply history.")
		return nil
	}
	for _, r := range records {
		_, _ = fmt.Fprintf(deps.Stdout, "%s  %s  %d change(s)\n",
			string(r.Timestamp), string(r.Status), len(r.Changes))
		if len(r.Error) > 0 {
			_, _ = fmt.Fprintf(deps.Stdout, "  error: %s\n", string(r.Error))
		}
		for _, c := range r.Changes {
			_, _ = fmt.Fprintf(deps.Stdout, "  %s %s %s\n",
				string(c.Type), string(c.Resource), string(c.Name))
		}
	}
	return nil
}
