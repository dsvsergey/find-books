package intake

import (
	"context"
	"crypto/sha256"
	"io"
	"os"
	"sync"
	"time"

	"findbooks/internal/catalog"
	"findbooks/internal/index"
	"findbooks/internal/textnorm"
)

// Match is what Copies.Find found. Exact means the same bytes; otherwise the
// file only looks like the same book.
type Match struct {
	Exact bool
	File  *index.BookFile // nil: no copy
}

// Copies tells whether a candidate is in the index already. It is safe for
// concurrent use.
type Copies struct {
	path func(index.BookFile) (string, bool)

	mu      sync.Mutex
	bySize  map[int64][]*index.BookFile
	byTitle map[string][]*index.BookFile
	hashes  map[hashKey][sha256.Size]byte
}

type hashKey struct {
	path, inner string
	size        int64
	mtime       time.Time
}

// onHash is called for every file hashed; a variable for tests.
var onHash = func(string) {}

// NewCopies looks among files; path finds an indexed file on its disk, false
// if the disk is not there.
func NewCopies(files []index.BookFile, path func(index.BookFile) (string, bool)) *Copies {
	c := &Copies{path: path, bySize: map[int64][]*index.BookFile{}, byTitle: map[string][]*index.BookFile{}, hashes: map[hashKey][sha256.Size]byte{}}
	c.Reset(files)
	return c
}

// Reset makes files the indexed ones; what was hashed stays known.
func (c *Copies) Reset(files []index.BookFile) {
	// built aside: a Find meanwhile sees either the old files or the new ones
	bySize, byTitle := make(map[int64][]*index.BookFile, len(files)), make(map[string][]*index.BookFile, len(files))
	for _, f := range files {
		size, title := c.sizeOf(f), textnorm.Normalize(f.Title)
		bySize[size] = append(bySize[size], &f)
		byTitle[title] = append(byTitle[title], &f)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bySize, c.byTitle = bySize, byTitle
}

// Add makes f count as indexed.
func (c *Copies) Add(f index.BookFile) {
	size, title := c.sizeOf(f), textnorm.Normalize(f.Title)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.bySize[size] = append(c.bySize[size], &f)
	c.byTitle[title] = append(c.byTitle[title], &f)
}

// sizeOf finds the size of a file whose parsing failed on the disk: the index
// does not know it.
func (c *Copies) sizeOf(f index.BookFile) int64 {
	if f.Size < 0 {
		if p, ok := c.path(f); ok {
			if fi, err := os.Stat(p); err == nil {
				return fi.Size()
			}
		}
	}
	return f.Size
}

func (c *Copies) Find(ctx context.Context, cand Candidate) (Match, error) {
	sizes := []struct {
		size  int64
		inner string
	}{{cand.Size, ""}}
	if cand.Inner != "" {
		sizes = append(sizes, struct {
			size  int64
			inner string
		}{cand.InnerSize, cand.Inner})
	}
	title := textnorm.Normalize(cand.Title)
	var likely *index.BookFile
	for _, s := range sizes {
		for _, f := range c.ofSize(s.size) {
			p, online := c.path(*f)
			if !online {
				if likely == nil && textnorm.Normalize(f.Title) == title {
					likely = f
				}
				continue
			}
			fi, err := os.Stat(p)
			if err != nil || fi.Size() != s.size {
				continue
			}
			theirs, err := c.hash(ctx, p, "", nil)
			if ctx.Err() != nil {
				return Match{}, ctx.Err()
			}
			if err != nil {
				continue
			}
			ours, err := c.hash(ctx, cand.Path, s.inner, &cand)
			if err != nil {
				return Match{}, err
			}
			if ours == theirs {
				return Match{Exact: true, File: f}, nil
			}
		}
	}
	authors := map[string]bool{}
	for _, a := range cand.Authors {
		authors[textnorm.Normalize(a)] = true
	}
	onlineLikely := false
	for _, f := range c.ofTitle(title) {
		for _, a := range catalog.SplitAuthors(f.Authors) {
			if !authors[textnorm.Normalize(a)] {
				continue
			}
			if _, online := c.path(*f); likely == nil || online && !onlineLikely {
				likely, onlineLikely = f, online
			}
		}
	}
	return Match{File: likely}, nil
}

func (c *Copies) ofSize(n int64) []*index.BookFile {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bySize[n]
}

func (c *Copies) ofTitle(t string) []*index.BookFile {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.byTitle[t]
}

// hash returns the digest of a file, or of the book inside an archive.
func (c *Copies) hash(ctx context.Context, p, inner string, cand *Candidate) (sum [sha256.Size]byte, err error) {
	fi, err := os.Stat(p)
	if err != nil {
		return sum, err
	}
	k := hashKey{p, inner, fi.Size(), fi.ModTime()}
	c.mu.Lock()
	sum, ok := c.hashes[k]
	c.mu.Unlock()
	if ok {
		return sum, nil
	}
	onHash(p)
	h := sha256.New()
	w := ctxWriter{ctx, h}
	if inner != "" {
		_, err = cand.WriteTo(w)
	} else {
		var f *os.File
		if f, err = os.Open(p); err == nil {
			_, err = io.Copy(w, f)
			f.Close()
		}
	}
	if err != nil {
		return sum, err
	}
	h.Sum(sum[:0])
	c.mu.Lock()
	c.hashes[k] = sum
	c.mu.Unlock()
	return sum, nil
}

// ctxWriter stops a copy when ctx is done. It has no ReadFrom, so every
// portion passes through Write.
type ctxWriter struct {
	ctx context.Context
	w   io.Writer
}

func (w ctxWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.w.Write(p)
}
