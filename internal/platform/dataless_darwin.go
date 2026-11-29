package platform

import (
	"io/fs"
	"syscall"
)

// sfDataless marks a file whose contents are only in the cloud.
const sfDataless = 0x40000000

// Dataless reports a cloud placeholder: reading it would download it.
func Dataless(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Flags&sfDataless != 0
}
