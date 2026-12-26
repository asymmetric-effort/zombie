//go:build embed_bundles

package bundles

import (
	"embed"
	"io/fs"
)

// data has the bundles. The directory does not exist in the repository: the
// build tool maps it to its output directory with "go build -overlay".
//
//go:embed all:data
var data embed.FS

// embedded returns the embedded bundles.
func embedded() (fs.FS, error) {
	return fs.Sub(data, "data")
}
