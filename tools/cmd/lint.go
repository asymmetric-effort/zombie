package cmd

func init() {
	Register(&Command{
		Name:  "lint",
		Short: "Run all linters",
		Long:  "Usage: go run ./tools lint\n\nRuns all linters: Go, C++, CMake, protobuf, YAML, JSON,\nMarkdown, workflows, restrictions, and licenses.",
		Run:   stubRun,
	})
}
