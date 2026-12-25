package cli

import (
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

var (
	ErrSecretInvalidName = errors.New("secret: name must be a camelCase identifier")
	ErrSecretSet         = errors.New("secret: set failed")
	ErrSecretGet         = errors.New("secret: get failed")
	ErrSecretReadStdin   = errors.New("secret: failed to read from stdin")
)

func newSecretCmd(deps *Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "secret", Short: "Manage secrets"}
	cmd.AddCommand(newSecretSetCmd(deps))
	cmd.AddCommand(newSecretGetCmd(deps))
	return cmd
}

func newSecretSetCmd(deps *Deps) *cobra.Command {
	var encrypt bool
	cmd := &cobra.Command{
		Use:   "set <function|service> <name>",
		Short: "Set a secret, read from standard input",
		Long: `Sets a secret for a function or service. The value is read from
standard input so it does not appear in the shell history.`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSecretSet(deps, []byte(args[0]), []byte(args[1]), encrypt)
		},
	}
	cmd.Flags().BoolVar(&encrypt, "encrypt", false, "enable encryption for the secret")
	return cmd
}

func newSecretGetCmd(deps *Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "get <function|service> <name>",
		Short: "Show the value of a secret",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSecretGet(deps, []byte(args[0]), []byte(args[1]))
		},
	}
}

func runSecretSet(deps *Deps, target []byte, name []byte, encrypt bool) error {
	if !isValidCamelCase(name) {
		return ErrSecretInvalidName
	}
	value, err := io.ReadAll(deps.Stdin)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSecretReadStdin, err)
	}
	for len(value) > 0 && (value[len(value)-1] == '\n' || value[len(value)-1] == '\r') {
		value = value[:len(value)-1]
	}
	if err := deps.Cluster.SetSecret(target, name, value, encrypt); err != nil {
		return fmt.Errorf("%w: %v", ErrSecretSet, err)
	}
	_, _ = fmt.Fprintf(deps.Stdout, "Secret %s set for %s.\n", string(name), string(target))
	return nil
}

func runSecretGet(deps *Deps, target []byte, name []byte) error {
	if !isValidCamelCase(name) {
		return ErrSecretInvalidName
	}
	value, err := deps.Cluster.GetSecret(target, name)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrSecretGet, err)
	}
	_, _ = fmt.Fprintln(deps.Stdout, string(value))
	return nil
}

func isValidCamelCase(name []byte) bool {
	if len(name) == 0 {
		return false
	}
	if name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}
