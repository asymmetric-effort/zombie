package cmd

// stubRun returns a function that always returns ErrNotImplemented.
func stubRun(_ []string) error {
	return ErrNotImplemented
}
