package conformance

import "path/filepath"

// localName reports whether p stays inside the folder it is relative to.
func localName(p string) bool { return filepath.IsLocal(filepath.FromSlash(p)) }
