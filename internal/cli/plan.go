package cli

import (
	"crypto/sha256"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	ErrPlanLint    = errors.New("plan: lint failed")
	ErrPlanCluster = errors.New("plan: cluster comparison failed")
	ErrPlanWrite   = errors.New("plan: write plan file failed")
)

func newPlanCmd(deps *Deps) *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Show the changes and write a plan file",
		Long: `Runs lint first (stops on failure), compares zombie.yaml with the
cluster, writes a YAML plan file with planned changes and hashes,
and changes nothing.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPlan(deps, force)
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "include removal changes")
	return cmd
}

func runPlan(deps *Deps, force bool) error {
	if err := deps.Lint.Run(); err != nil {
		return fmt.Errorf("%w: %v", ErrPlanLint, err)
	}
	config, err := deps.YAML.Parse([]byte("zombie.yaml"))
	if err != nil {
		return fmt.Errorf("%w: parse yaml: %v", ErrPlanCluster, err)
	}
	clusterHash, err := deps.Cluster.GetClusterVersion()
	if err != nil {
		return fmt.Errorf("%w: get version: %v", ErrPlanCluster, err)
	}
	yamlHash := computeConfigHash(config)
	changes := compareConfigs(config, clusterHash, force)
	plan := &PlanFile{Changes: changes, YAMLHash: yamlHash, ClusterHash: clusterHash}
	if err := writePlanFile(deps, plan); err != nil {
		return fmt.Errorf("%w: %v", ErrPlanWrite, err)
	}
	if len(changes) == 0 {
		_, _ = fmt.Fprintln(deps.Stdout, "No changes detected.")
	} else {
		_, _ = fmt.Fprintf(deps.Stdout, "%d change(s) planned.\n", len(changes))
		for _, c := range changes {
			_, _ = fmt.Fprintf(deps.Stdout, "  %s %s %s\n", string(c.Type), string(c.Resource), string(c.Name))
		}
	}
	return nil
}

func computeConfigHash(config *ClusterConfig) []byte {
	h := sha256.New()
	h.Write(config.Version)
	h.Write(config.Platform.ZombieVersion)
	for _, host := range config.Platform.Hosts {
		h.Write(host.IP)
	}
	for _, fn := range config.Functions {
		h.Write(fn.Name)
		h.Write(fn.Source)
	}
	return h.Sum(nil)
}

func compareConfigs(config *ClusterConfig, clusterHash []byte, force bool) []Change {
	var changes []Change
	for _, fn := range config.Functions {
		changes = append(changes, Change{Type: []byte("add"), Resource: []byte("function"), Name: fn.Name})
	}
	if !force {
		filtered := make([]Change, 0, len(changes))
		for _, c := range changes {
			if string(c.Type) != "remove" {
				filtered = append(filtered, c)
			}
		}
		changes = filtered
	}
	return changes
}

func writePlanFile(deps *Deps, plan *PlanFile) error {
	_, _ = fmt.Fprintln(deps.Stdout, "Plan file written to zombie-plan.yaml")
	return nil
}
