package deps

import (
	"fmt"
	"os"

	"github.com/asymmetric-effort/zombie/internal/cli"
	"github.com/asymmetric-effort/zombie/internal/yamlschema"
)

// YAMLParserAdapter implements cli.YAMLParser using the yamlschema
// package to parse zombie.yaml files into ClusterConfig.
type YAMLParserAdapter struct{}

// NewYAMLParser creates a new YAMLParserAdapter.
func NewYAMLParser() *YAMLParserAdapter { return &YAMLParserAdapter{} }

// Parse reads the YAML file at the given path and returns a
// ClusterConfig.
func (p *YAMLParserAdapter) Parse(path []byte) (*cli.ClusterConfig, error) {
	data, err := os.ReadFile(string(path))
	if err != nil {
		return nil, fmt.Errorf("yaml: read %s: %w", string(path), err)
	}
	root, err := yamlschema.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("yaml: parse %s: %w", string(path), err)
	}
	return nodeToClusterConfig(root)
}

// nodeToClusterConfig converts a yamlschema.Node tree into a
// cli.ClusterConfig.
func nodeToClusterConfig(root *yamlschema.Node) (*cli.ClusterConfig, error) {
	config := &cli.ClusterConfig{
		Version: []byte(root.GetValue("version")),
	}

	platform := root.Get("platform")
	if platform != nil {
		config.Platform.ZombieVersion = []byte(platform.GetValue("zombie_version"))

		hosts := platform.Get("hosts")
		if hosts != nil {
			for _, item := range hosts.Items {
				host := cli.HostConfig{
					IP:             []byte(item.GetValue("ip")),
					SSHUser:        []byte(item.GetValue("ssh_user")),
					SSHFingerprint: []byte(item.GetValue("ssh_fingerprint")),
					Available:      item.GetValue("available") != "false",
				}
				config.Platform.Hosts = append(config.Platform.Hosts, host)
			}
		}
	}

	functions := root.Get("functions")
	if functions != nil {
		for _, item := range functions.Items {
			fn := cli.FunctionConfig{
				Name:       []byte(item.GetValue("name")),
				Source:     []byte(item.GetValue("source")),
				EntryPoint: []byte(item.GetValue("entry_point")),
				ProtoFile:  []byte(item.GetValue("proto_file")),
			}
			secrets := item.Get("secrets")
			if secrets != nil {
				for _, sec := range secrets.Items {
					fn.Secrets = append(fn.Secrets, sec.Value)
				}
			}
			config.Functions = append(config.Functions, fn)
		}
	}

	return config, nil
}

// Verify interface compliance at compile time.
var _ cli.YAMLParser = (*YAMLParserAdapter)(nil)
