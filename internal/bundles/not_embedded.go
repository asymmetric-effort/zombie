//go:build !embed_bundles

package bundles

import "io/fs"

// embedded reports that this binary has no bundles.
func embedded() (fs.FS, error) {
	return nil, ErrNotEmbedded
}
