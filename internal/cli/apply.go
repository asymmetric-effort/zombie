package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var (
	ErrApplyConflict             = errors.New("apply: conflict — cluster changed after plan")
	ErrApplyDeadHost             = errors.New("apply: dead host has tombstone")
	ErrApplyMissingSecret        = errors.New("apply: missing secret")
	ErrApplyRemovalRequiresForce = errors.New("apply: removal requires --force")
	ErrApplyRollback             = errors.New("apply: rolled back due to failure")
	ErrApplyCIS                  = errors.New("apply: CIS verification failed")
	ErrApplyHealth               = errors.New("apply: health check failed")
)

func newApplyCmd(deps *Deps) *cobra.Command {
	var force bool
	var functionLock bool
	cmd := &cobra.Command{
		Use:   "apply [plan-file]",
		Short: "Make the cluster match zombie.yaml",
		Long: `Executes the plan with pre-checks (conflict, dead host, missing
secret). Joins new hosts first, waits for health, then makes other
changes. Rolls back on failure. Verifies and repairs CIS hardening.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var planPath []byte
			if len(args) > 0 {
				planPath = []byte(args[0])
			}
			return runApply(deps, planPath, force, functionLock)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "allow removal of functions and hosts")
	cmd.Flags().BoolVar(&functionLock, "function-lock", false, "leave function lock in place after apply")
	cmd.AddCommand(newApplyLogsCmd(deps))
	return cmd
}

func runApply(deps *Deps, planPath []byte, force bool, functionLock bool) error {
	var plan *PlanFile

	if len(planPath) > 0 {
		var err error
		plan, err = loadPlanFile(planPath)
		if err != nil {
			return fmt.Errorf("apply: load plan: %w", err)
		}
	} else {
		config, err := deps.YAML.Parse([]byte("zombie.yaml"))
		if err != nil {
			return fmt.Errorf("apply: parse yaml: %w", err)
		}
		if err := deps.Lint.Run(); err != nil {
			return fmt.Errorf("apply: lint failed: %w", err)
		}
		clusterHash, err := deps.Cluster.GetClusterVersion()
		if err != nil {
			return fmt.Errorf("apply: get version: %w", err)
		}
		yamlHash := computeConfigHash(config)
		changes := compareConfigs(config, clusterHash, force)
		plan = &PlanFile{Changes: changes, YAMLHash: yamlHash, ClusterHash: clusterHash}
	}

	if err := preApplyChecks(deps, plan, force, functionLock); err != nil {
		return err
	}
	if err := verifyCISAllHosts(deps); err != nil {
		return fmt.Errorf("%w: %v", ErrApplyCIS, err)
	}

	var joinChanges, otherChanges []Change
	for _, c := range plan.Changes {
		if string(c.Type) == "add" && string(c.Resource) == "host" {
			joinChanges = append(joinChanges, c)
		} else {
			otherChanges = append(otherChanges, c)
		}
	}

	if len(joinChanges) > 0 {
		if err := deps.Cluster.ApplyChanges(joinChanges); err != nil {
			_ = deps.Cluster.Rollback()
			return fmt.Errorf("%w: join hosts: %v", ErrApplyRollback, err)
		}
		if err := deps.Cluster.WaitHealthy(); err != nil {
			_ = deps.Cluster.Rollback()
			return fmt.Errorf("%w: health wait: %v", ErrApplyHealth, err)
		}
	}

	if len(otherChanges) > 0 {
		if err := deps.Cluster.ApplyChanges(otherChanges); err != nil {
			_ = deps.Cluster.Rollback()
			return fmt.Errorf("%w: apply changes: %v", ErrApplyRollback, err)
		}
	}

	if functionLock {
		if err := deps.Cluster.FunctionLock(); err != nil {
			return fmt.Errorf("apply: function lock: %w", err)
		}
	}

	_, _ = fmt.Fprintln(deps.Stdout, "Apply complete.")
	return nil
}

func preApplyChecks(deps *Deps, plan *PlanFile, force bool, functionLock bool) error {
	currentHash, err := deps.Cluster.GetClusterVersion()
	if err != nil {
		return fmt.Errorf("apply: get version: %w", err)
	}
	if !bytes.Equal(currentHash, plan.ClusterHash) {
		return ErrApplyConflict
	}
	if !force {
		for _, c := range plan.Changes {
			if string(c.Type) == "remove" {
				return ErrApplyRemovalRequiresForce
			}
		}
	}

	// Check for tombstoned (dead) hosts.
	var hosts [][]byte
	for _, c := range plan.Changes {
		if string(c.Resource) == "host" {
			hosts = append(hosts, c.Name)
		}
	}
	if len(hosts) > 0 {
		dead, err := deps.Cluster.CheckTombstones(hosts)
		if err != nil {
			return fmt.Errorf("apply: check tombstones: %w", err)
		}
		if len(dead) > 0 {
			return fmt.Errorf("%w: %s", ErrApplyDeadHost, dead[0])
		}
	}

	// Check for missing secrets.
	var functions [][]byte
	for _, c := range plan.Changes {
		if string(c.Resource) == "function" {
			functions = append(functions, c.Name)
		}
	}
	if len(functions) > 0 {
		missing, err := deps.Cluster.CheckSecrets(functions)
		if err != nil {
			return fmt.Errorf("apply: check secrets: %w", err)
		}
		if len(missing) > 0 {
			if functionLock {
				// Under --function-lock, warn but continue.
				_, _ = fmt.Fprintf(deps.Stderr, "Warning: missing secrets: %s\n", missing[0])
			} else {
				return fmt.Errorf("%w: %s", ErrApplyMissingSecret, missing[0])
			}
		}
	}

	return nil
}

func verifyCISAllHosts(deps *Deps) error {
	ok, err := deps.CIS.Verify(deps.SSH)
	if err != nil {
		return err
	}
	if !ok {
		return deps.CIS.Repair(deps.SSH)
	}
	return nil
}

// loadPlanFileFunc allows testing to inject a custom loader.
var loadPlanFileFunc = defaultLoadPlanFile

func loadPlanFile(path []byte) (*PlanFile, error) {
	return loadPlanFileFunc(path)
}

func defaultLoadPlanFile(path []byte) (*PlanFile, error) {
	data, err := os.ReadFile(string(path))
	if err != nil {
		return nil, fmt.Errorf("plan: read %s: %w", string(path), err)
	}
	plan := &PlanFile{}
	plan.YAMLHash, plan.ClusterHash, plan.Changes = parsePlanData(data)
	return plan, nil
}

// parsePlanData extracts plan fields from raw YAML bytes using simple
// line-based parsing.
func parsePlanData(data []byte) (yamlHash []byte, clusterHash []byte, changes []Change) {
	lines := bytes.Split(data, []byte("\n"))
	for _, line := range lines {
		trimmed := bytes.TrimSpace(line)
		if bytes.HasPrefix(trimmed, []byte("yaml_hash:")) {
			yamlHash = bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("yaml_hash:")))
		}
		if bytes.HasPrefix(trimmed, []byte("cluster_hash:")) {
			clusterHash = bytes.TrimSpace(bytes.TrimPrefix(trimmed, []byte("cluster_hash:")))
		}
	}
	return yamlHash, clusterHash, nil
}
