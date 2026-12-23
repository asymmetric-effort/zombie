package cmd

func init() {
	Register(&Command{
		Name:  "e2e",
		Short: "Run end-to-end tests",
		Long:  "Usage: go run ./tools e2e\n\nRuns end-to-end tests against built binaries.",
		Run:   stubRun,
	})
}
