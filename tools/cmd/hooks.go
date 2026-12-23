package cmd

func init() {
	Register(&Command{
		Name:  "hooks",
		Short: "Install pre-commit hook",
		Long:  "Usage: go run ./tools hooks\n\nInstalls a pre-commit hook as a compiled Go binary\n(not a shell script).",
		Run:   stubRun,
	})
}
