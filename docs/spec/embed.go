// Package spec carries the specification documents and their test vectors as an
// embedded filesystem, so `ynd conformance` needs nothing but the binary. They
// live under docs/ for the reason docs/schema does: the published documents are
// the compiled-in source of truth.
package spec

import "embed"

// FS holds every spec document (<spec>.md) and its vectors
// (vectors/<spec>/<ID>.yaml), rooted at this directory.
//
//go:embed *.md all:vectors
var FS embed.FS
