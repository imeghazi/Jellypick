// Package buildinfo holds the facts stamped into the binary at build time.
package buildinfo

// Version is the release the binary was built from. The image build reads it
// from backend/web/package.json, the single place the version is written, and
// stamps it in with:
//
//	-ldflags "-X github.com/imeghazi/jellypick/backend/internal/buildinfo.Version=2.0.0"
//
// A plain go build or go run leaves it at "dev".
var Version = "dev"
