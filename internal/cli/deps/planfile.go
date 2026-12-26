package deps

import (
	"fmt"
	"os"

	"github.com/asymmetric-effort/zombie/internal/cli"
	"github.com/asymmetric-effort/zombie/internal/yamlschema"
)

// LoadPlanFile reads and parses a plan file from disk, returning a
// cli.PlanFile. This replaces the dummy implementation that returned
// an empty PlanFile.
func LoadPlanFile(path []byte) (*cli.PlanFile, error) {
	data, err := os.ReadFile(string(path))
	if err != nil {
		return nil, fmt.Errorf("plan: read %s: %w", string(path), err)
	}
	root, err := yamlschema.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("plan: parse %s: %w", string(path), err)
	}
	plan := &cli.PlanFile{
		YAMLHash:    []byte(root.GetValue("yaml_hash")),
		ClusterHash: []byte(root.GetValue("cluster_hash")),
	}

	changes := root.Get("changes")
	if changes != nil {
		for _, item := range changes.Items {
			change := cli.Change{
				Type:     []byte(item.GetValue("type")),
				Resource: []byte(item.GetValue("resource")),
				Name:     []byte(item.GetValue("name")),
				Details:  []byte(item.GetValue("details")),
			}
			plan.Changes = append(plan.Changes, change)
		}
	}
	return plan, nil
}
