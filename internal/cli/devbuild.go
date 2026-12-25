package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

var (
	ErrDevBuildYAML     = errors.New("dev build: failed to parse zombie.yaml")
	ErrDevBuildGenerate = errors.New("dev build: code generation failed")
	ErrDevBuildCompile  = errors.New("dev build: compilation failed")
)

func newDevBuildCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "build",
		Short: "Build the binary of each function",
		Long: `Generates main for each function, generates typed calls from each
function's .proto file, and builds static Go binaries. File names are
lowercase with hyphens from the logical name.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDevBuild(deps)
		},
	}
}

func runDevBuild(deps *Deps) error {
	config, err := deps.YAML.Parse([]byte("zombie.yaml"))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrDevBuildYAML, err)
	}
	for _, fn := range config.Functions {
		_, _ = fmt.Fprintf(deps.Stdout, "Generating main for %s...\n", string(fn.Name))
		mainCode, err := deps.Build.GenerateMain(fn.Name, fn.EntryPoint)
		if err != nil {
			return fmt.Errorf("%w: generate main for %s: %v", ErrDevBuildGenerate, string(fn.Name), err)
		}
		_ = mainCode

		if len(fn.ProtoFile) > 0 {
			_, _ = fmt.Fprintf(deps.Stdout, "Generating typed calls for %s...\n", string(fn.Name))
			if _, err := deps.Build.GenerateTypedCalls(fn.ProtoFile); err != nil {
				return fmt.Errorf("%w: generate calls for %s: %v", ErrDevBuildGenerate, string(fn.Name), err)
			}
		}

		binaryName := camelToHyphen(fn.Name)
		_, _ = fmt.Fprintf(deps.Stdout, "Building %s...\n", string(binaryName))
		if _, err := deps.Build.BuildFunction(fn.Name, fn.Source, fn.EntryPoint, fn.ProtoFile); err != nil {
			return fmt.Errorf("%w: build %s: %v", ErrDevBuildCompile, string(fn.Name), err)
		}
	}
	_, _ = fmt.Fprintln(deps.Stdout, "Build complete.")
	return nil
}

func camelToHyphen(name []byte) []byte {
	if len(name) == 0 {
		return nil
	}
	result := make([]byte, 0, len(name)+4)
	for i, c := range name {
		if c >= 'A' && c <= 'Z' {
			if i > 0 {
				result = append(result, '-')
			}
			result = append(result, c+32)
		} else {
			result = append(result, c)
		}
	}
	return result
}
