//go:build !darwin

package platform

import "io/fs"

// Dataless reports a cloud placeholder: reading it would download it.
func Dataless(fs.FileInfo) bool { return false }
