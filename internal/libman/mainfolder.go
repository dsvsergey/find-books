package libman

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"findbooks/internal/config"
	"findbooks/internal/index"
	"findbooks/internal/library"
)

var (
	ErrCalibre     = errors.New("the folder belongs to Calibre")
	ErrNotDir      = errors.New("not a folder")
	ErrMainOffline = errors.New("the main folder is not available")
)

// defaultMain is the name of the main folder in the home folder.
const defaultMain = "Книги"

// Main is the folder new books go to, and the library it belongs to.
type Main struct {
	Dir     string
	Library index.Library
	Root    string // of the library
	Prefix  string // of Dir under Root, with "/"; "" if it is Root
	New     bool   // the library was registered just now
}

// MainDir returns the main folder of the settings; it may not exist.
func MainDir(c config.Config) (string, error) {
	if c.MainDir != "" {
		return c.MainDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, defaultMain), nil
}

// CheckMain refuses folders that books must not be written to: those of a
// Calibre library, which would not notice them.
func CheckMain(dir string) error {
	p, err := filepath.EvalSymlinks(dir)
	if errors.Is(err, fs.ErrNotExist) {
		parent, perr := filepath.EvalSymlinks(filepath.Dir(dir))
		if perr != nil {
			return perr
		}
		p, err = filepath.Join(parent, filepath.Base(dir)), nil
	} else if err == nil {
		var fi fs.FileInfo
		if fi, err = os.Stat(p); err == nil && !fi.IsDir() {
			return ErrNotDir
		}
	}
	if err != nil {
		return err
	}
	for {
		if _, err := os.Lstat(filepath.Join(p, "metadata.db")); err == nil {
			return ErrCalibre
		}
		up := filepath.Dir(p)
		if up == p {
			return nil
		}
		p = up
	}
}

// PeekMain returns the main folder and what is wrong with it; unlike OpenMain
// it creates nothing.
func PeekMain(c config.Config) (string, error) {
	dir, err := MainDir(c)
	if err != nil {
		return "", err
	}
	if err := CheckMain(dir); err != nil {
		return dir, offline(err)
	}
	if c.MainDir == "" {
		return dir, nil
	}
	loc, err := library.Locate(dir)
	if err != nil {
		if _, serr := os.Stat(dir); serr != nil {
			err = offline(serr)
		}
		return dir, err
	}
	if c.MainVolume != "" && loc.VolumeID != c.MainVolume {
		return dir, ErrMainOffline
	}
	return dir, nil
}

// OpenMain makes the main folder ready. The default folder is created when
// missing; a chosen one is not: its disk is probably away, and an empty folder
// in its place would take books that nobody finds later.
func OpenMain(st *index.Store, c config.Config) (Main, error) {
	dir, err := PeekMain(c)
	if err != nil {
		return Main{}, err
	}
	if c.MainDir == "" {
		if err := os.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return Main{}, err
		}
	}
	loc, err := library.Locate(dir)
	if err != nil {
		return Main{}, err
	}
	libs, err := st.Libraries()
	if err != nil {
		return Main{}, err
	}
	var m Main
	found := false
	for _, l := range libs {
		if l.VolumeID != loc.VolumeID {
			continue
		}
		if rest, ok := below(loc.RootRel, l.RootRel); ok && (!found || len(rest) < len(m.Prefix)) {
			m.Library, m.Prefix, found = l, rest, true
		}
	}
	if !found {
		if m.Library, err = registerNew(st, dir); err != nil {
			return Main{}, err
		}
		m.New = true
	}
	root, ok := library.Root(m.Library.VolumeID, m.Library.RootRel)
	if !ok {
		return Main{}, ErrMainOffline
	}
	m.Root, m.Dir = root, filepath.Join(root, filepath.FromSlash(m.Prefix))
	return m, nil
}

func offline(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%w: %w", ErrMainOffline, err)
	}
	return err
}

// below returns what rel has after root, both with "/" on one disk.
func below(rel, root string) (string, bool) {
	if rel == root {
		return "", true
	}
	if root == "." {
		return rel, true
	}
	return strings.CutPrefix(rel, root+"/")
}

func registerNew(st *index.Store, dir string) (index.Library, error) {
	name := filepath.Base(dir)
	for i := 2; ; i++ {
		l, _, err := Register(st, dir, name)
		if !errors.Is(err, index.ErrExists) || i > 99 {
			return l, err
		}
		name = fmt.Sprintf("%s (%d)", filepath.Base(dir), i)
	}
}

// SetMain makes dir, an existing folder, the main one.
func SetMain(dir string) error {
	if err := CheckMain(dir); err != nil {
		return err
	}
	loc, err := library.Locate(dir)
	if err != nil {
		return err
	}
	c, err := config.Load()
	if err != nil {
		return err
	}
	c.MainDir, c.MainVolume = dir, loc.VolumeID
	return config.Save(c)
}
