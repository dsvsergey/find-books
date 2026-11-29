package sidecar

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/text/unicode/norm"

	"findbooks/internal/opf"
)

const goodOPF = `<?xml version="1.0"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
<metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Назва</dc:title></metadata>
</package>`

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	opfPath := write(t, dir, "metadata.opf", goodOPF)
	coverPath := write(t, dir, "cover.jpg", "jpg")

	r := Find(dir, []string{"Book", "Book"})
	if r.OPF != opfPath || r.Cover != coverPath || r.Stamp == "" {
		t.Fatalf("got %+v", r)
	}
	if got := Find(dir, []string{"A", "B"}); got != (Ref{}) {
		t.Errorf("two books: %+v", got)
	}
	if got := Find(dir, nil); got != (Ref{}) {
		t.Errorf("no stems: %+v", got)
	}

	os.Remove(coverPath)
	if r := Find(dir, []string{"Book"}); r.OPF != opfPath || r.Cover != "" {
		t.Errorf("no cover: %+v", r)
	}

	os.Remove(opfPath)
	write(t, dir, "cover.jpg", "jpg")
	if got := Find(dir, []string{"Book"}); got != (Ref{}) {
		t.Errorf("cover only: %+v", got)
	}
}

func TestFindIgnoresNonRegular(t *testing.T) {
	dir := t.TempDir()
	// directory named metadata.opf
	if err := os.Mkdir(filepath.Join(dir, "metadata.opf"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Find(dir, []string{"B"}); got != (Ref{}) {
		t.Errorf("dir as opf: %+v", got)
	}
	os.Remove(filepath.Join(dir, "metadata.opf"))

	// symlinked opf and cover
	target := write(t, t.TempDir(), "x", "data")
	if err := os.Symlink(target, filepath.Join(dir, "metadata.opf")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	if got := Find(dir, []string{"B"}); got != (Ref{}) {
		t.Errorf("symlink opf: %+v", got)
	}
	os.Remove(filepath.Join(dir, "metadata.opf"))
	write(t, dir, "metadata.opf", goodOPF)
	if err := os.Symlink(target, filepath.Join(dir, "cover.jpg")); err != nil {
		t.Fatal(err)
	}
	if r := Find(dir, []string{"B"}); r.OPF == "" || r.Cover != "" {
		t.Errorf("symlink cover: %+v", r)
	}
}

func TestFindNormalizesNames(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "metadata.opf", goodOPF)
	nfc := norm.NFC.String("Ёлка")
	nfd := norm.NFD.String("Ёлка")
	if nfc == nfd {
		t.Fatal("test needs distinct forms")
	}
	if r := Find(dir, []string{nfc, nfd}); r.OPF == "" {
		t.Errorf("NFC and NFD should be one book: %+v", r)
	}
	if r := Find(dir, []string{"Ёлка", "ёлка"}); r.OPF != "" {
		t.Errorf("case-sensitive: %+v", r)
	}
}

func TestStampChanges(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	set := func(p string, d time.Duration) {
		t.Helper()
		if err := os.Chtimes(p, base.Add(d), base.Add(d)); err != nil {
			t.Fatal(err)
		}
	}
	opfPath := write(t, dir, "metadata.opf", goodOPF)
	coverPath := write(t, dir, "cover.jpg", "jpg")
	set(opfPath, 0)
	set(coverPath, 0)
	stamp := func() string { return Find(dir, []string{"B"}).Stamp }
	seen := map[string]string{"initial": stamp()}
	check := func(name string) {
		t.Helper()
		s := stamp()
		for prev, v := range seen {
			if v == s {
				t.Errorf("%s: stamp equals %s: %q", name, prev, s)
			}
		}
		seen[name] = s
	}

	set(opfPath, time.Second)
	check("opf mtime only")
	write(t, dir, "metadata.opf", goodOPF+"\n")
	set(opfPath, time.Second) // same mtime as before, size differs
	check("opf size only")
	set(coverPath, time.Second)
	check("cover mtime only")
	write(t, dir, "cover.jpg", "jpg2")
	set(coverPath, time.Second)
	check("cover size only")
	os.Remove(coverPath)
	check("cover removed")
	write(t, dir, "cover.jpg", "jpg")
	set(coverPath, 5*time.Second)
	check("cover added")
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "metadata.opf", goodOPF)
	write(t, dir, "cover.jpg", "JPEG")
	d := Load(Find(dir, []string{"B"}))
	if d.OPFErr != nil || d.CoverErr != nil || d.Package == nil || d.Package.Title != "Назва" || string(d.Cover) != "JPEG" {
		t.Fatalf("got %+v", d)
	}

	write(t, dir, "metadata.opf", "<package><metadata>")
	d = Load(Find(dir, []string{"B"}))
	if d.OPFErr == nil || d.Package != nil || string(d.Cover) != "JPEG" {
		t.Errorf("broken opf: %+v", d)
	}

	if d := Load(Ref{}); d.Package != nil || d.Cover != nil || d.OPFErr != nil || d.CoverErr != nil {
		t.Errorf("zero ref: %+v", d)
	}
}

func TestLoadVanished(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "metadata.opf", goodOPF)
	write(t, dir, "cover.jpg", "JPEG")
	r := Find(dir, []string{"B"})
	os.Remove(r.OPF)
	os.Remove(r.Cover)
	d := Load(r)
	if d.OPFErr == nil || d.CoverErr == nil || d.Package != nil || d.Cover != nil {
		t.Errorf("vanished: %+v", d)
	}
	r.Cover = ""
	if d := Load(r); d.CoverErr != nil {
		t.Errorf("no cover requested: %v", d.CoverErr)
	}
}

func TestLoadCoverTooLarge(t *testing.T) {
	old := maxCover
	maxCover = 8
	defer func() { maxCover = old }()
	dir := t.TempDir()
	write(t, dir, "metadata.opf", goodOPF)
	write(t, dir, "cover.jpg", "123456789")
	d := Load(Find(dir, []string{"B"}))
	if !errors.Is(d.CoverErr, opf.ErrTooLarge) || d.Cover != nil || d.Package == nil {
		t.Errorf("over limit: %+v", d)
	}
	write(t, dir, "cover.jpg", "12345678")
	if d := Load(Find(dir, []string{"B"})); d.CoverErr != nil || len(d.Cover) != 8 {
		t.Errorf("at limit: %+v", d)
	}
}
