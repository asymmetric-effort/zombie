package cmd

func init() {
	Register(&Command{
		Name:  "build",
		Short: "Build all binaries and containers",
		Long:  "Usage: go run ./tools build\n\nBuilds libcoffin (static), service binaries, containers,\nzombied, and the CLI.",
		Run:   stubRun,
	})
}
