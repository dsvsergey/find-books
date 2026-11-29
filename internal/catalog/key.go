// Package catalog turns indexed files into the books people see: one entry
// may have several formats.
package catalog

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"findbooks/internal/index"
)

// Key names an indexed file for the outside world; it survives re-reading.
type Key string

func MakeKey(libraryID int64, relPath string) Key {
	return Key(base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(libraryID, 10) + "\x00" + relPath)))
}

// Split returns what the key was made from; false if it is not a key.
func (k Key) Split() (libraryID int64, relPath string, ok bool) {
	b, err := base64.RawURLEncoding.DecodeString(string(k))
	if err != nil {
		return 0, "", false
	}
	id, rel, _ := strings.Cut(string(b), "\x00")
	libraryID, err = strconv.ParseInt(id, 10, 64)
	if err != nil || rel == "" || MakeKey(libraryID, rel) != k {
		return 0, "", false
	}
	return libraryID, rel, true
}

// Version changes whenever the file or the Calibre data next to it does.
func Version(f index.BookFile) string {
	return digest(fmt.Sprintf("%d\x00%d\x00%s", f.Size, f.MTime, f.Sidecar))
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}
