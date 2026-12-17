//go:build !unix

package vault

import "io/fs"

// checkOwner: file ownership is only checked on Unix, where the server runs.
func checkOwner(fs.FileInfo) error { return nil }
