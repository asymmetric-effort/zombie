package cmd

func init() {
	Register(&Command{
		Name:  "changes",
		Short: "Select CI stages needed for a change",
		Long:  "Usage: go run ./tools changes <commit>\n\nAnalyzes the given commit to determine which CI stages\nand files are affected, selecting the minimum set of\nstages needed.",
		Run:   stubRun,
	})
}
