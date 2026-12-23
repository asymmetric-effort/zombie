package cmd

func init() {
	Register(&Command{
		Name:  "cover",
		Short: "Run tests with coverage enforcement",
		Long:  "Usage: go run ./tools cover\n\nRuns tests with coverage measurement. Fails if Go or C++\ncoverage falls below 98%%.",
		Run:   stubRun,
	})
}
