// Package web carries the compiled single page application inside the binary so
// the interface and the API are served from the same origin.
package web

import (
	"embed"
	"fmt"
	"io/fs"
)

// assets holds the Vite build output. The frontend has to be built before the
// Go binary is compiled, otherwise this tree is empty.
//
//go:embed all:dist
var assets embed.FS

// Files returns the compiled interface as a file system rooted at the build
// output directory, so callers resolve "/assets/app.js" rather than
// "dist/assets/app.js".
//
// It returns an error when the embedded tree has no entry document, which means
// the frontend was never built before the binary was compiled.
func Files() (fs.FS, error) {
	root, err := fs.Sub(assets, "dist")
	if err != nil {
		return nil, fmt.Errorf("locating the embedded interface: %w", err)
	}

	if _, statErr := fs.Stat(root, "index.html"); statErr != nil {
		return nil, fmt.Errorf(
			"the embedded interface has no index.html, run the frontend build first: %w", statErr)
	}

	return root, nil
}
