package cmd

func init() {
	Register(&Command{
		Name:  "test",
		Short: "Run unit and integration tests",
		Long:  "Usage: go run ./tools test\n\nRuns unit and integration tests for Go and C++ (GoogleTest).",
		Run:   stubRun,
	})
}
