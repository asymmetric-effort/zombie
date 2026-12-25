package yamlschema

// Validate runs all validation checks on the given zombie.yaml
// content. baseDir is used to resolve relative source paths.
// It returns a *ValidationError if any check fails, or nil on success.
func Validate(data []byte, baseDir string) error {
	root, err := Parse(data)
	if err != nil {
		return err
	}

	// Apply defaults before validation.
	ApplyHostDefaults(root)

	var all []Failure

	all = append(all, ValidateKeys(root)...)
	all = append(all, ValidateFunctions(root, baseDir)...)
	all = append(all, ValidateNetwork(root)...)
	all = append(all, ValidateSchedules(root)...)

	if len(all) > 0 {
		return &ValidationError{Failures: all}
	}
	return nil
}
