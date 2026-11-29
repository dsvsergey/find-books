package cover

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
)

func gradient(w, h int) *image.RGBA {
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.RGBA{uint8(x), uint8(y), 100, 255})
		}
	}
	return m
}

func encodePNG(t *testing.T, m image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestThumbnailFits(t *testing.T) {
	cases := []struct{ w, h, wantW, wantH int }{
		{600, 900, 300, 450},
		{1000, 500, 300, 150},
		{100, 150, 100, 150},
	}
	for _, c := range cases {
		th, err := Thumbnail(encodePNG(t, gradient(c.w, c.h)))
		if err != nil {
			t.Fatalf("%dx%d: %v", c.w, c.h, err)
		}
		if th.MIME != "image/jpeg" || th.Width != c.wantW || th.Height != c.wantH {
			t.Errorf("%dx%d: got %s %dx%d, want image/jpeg %dx%d", c.w, c.h, th.MIME, th.Width, th.Height, c.wantW, c.wantH)
		}
		img, err := jpeg.Decode(bytes.NewReader(th.Data))
		if err != nil {
			t.Fatalf("%dx%d: output is not JPEG: %v", c.w, c.h, err)
		}
		if b := img.Bounds(); b.Dx() != c.wantW || b.Dy() != c.wantH {
			t.Errorf("%dx%d: decoded %v, want %dx%d", c.w, c.h, b, c.wantW, c.wantH)
		}
	}
}

func TestThumbnailMinSide(t *testing.T) {
	th, err := Thumbnail(encodePNG(t, gradient(3000, 2)))
	if err != nil {
		t.Fatal(err)
	}
	if th.Width != 300 || th.Height < 1 {
		t.Errorf("got %dx%d", th.Width, th.Height)
	}
}

func TestThumbnailFormats(t *testing.T) {
	m := gradient(64, 96)
	var jb, gb bytes.Buffer
	if err := jpeg.Encode(&jb, m, nil); err != nil {
		t.Fatal(err)
	}
	if err := gif.Encode(&gb, m, nil); err != nil {
		t.Fatal(err)
	}
	webp, err := os.ReadFile("testdata/small.webp")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"png": encodePNG(t, m), "gif": gb.Bytes(), "jpeg": jb.Bytes(), "webp": webp,
	} {
		th, err := Thumbnail(data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if th.Width != 64 || th.Height != 96 || len(th.Data) == 0 {
			t.Errorf("%s: got %dx%d, %d bytes", name, th.Width, th.Height, len(th.Data))
		}
	}
}

func TestThumbnailTransparentOnWhite(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 40, 40)) // fully transparent
	th, err := Thumbnail(encodePNG(t, m))
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(th.Data))
	if err != nil {
		t.Fatal(err)
	}
	r, g, b, _ := img.At(20, 20).RGBA()
	if r>>8 < 250 || g>>8 < 250 || b>>8 < 250 {
		t.Errorf("center pixel %d %d %d, want white", r>>8, g>>8, b>>8)
	}
}

func pngHeader(w, h uint32) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9] = 8, 2
	binary.Write(&b, binary.BigEndian, uint32(13))
	chunk := append([]byte("IHDR"), ihdr...)
	b.Write(chunk)
	binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	return b.Bytes()
}

func TestThumbnailLimits(t *testing.T) {
	if _, err := Thumbnail(make([]byte, MaxBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversized bytes: got %v, want ErrTooLarge", err)
	}
	if _, err := Thumbnail(pngHeader(10000, 10000)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversized pixels: got %v, want ErrTooLarge", err)
	}
	old := decode
	defer func() { decode = old }()
	decode = func([]byte) (image.Image, error) { return gradient(10, 10), nil }
	for _, c := range []struct {
		w, h uint32
		ok   bool
	}{
		{1, MaxSide, true}, {MaxSide, 1, true}, {1, MaxSide + 1, false}, {MaxSide + 1, 1, false}, {1, 30_000_000, false},
	} {
		if _, err := Thumbnail(pngHeader(c.w, c.h)); c.ok && err != nil || !c.ok && !errors.Is(err, ErrTooLarge) {
			t.Errorf("%dx%d: %v", c.w, c.h, err)
		}
	}
}

func TestThumbnailGarbage(t *testing.T) {
	if _, err := Thumbnail([]byte("definitely not an image")); err == nil {
		t.Error("want error")
	}
}

func TestThumbnailRecovers(t *testing.T) {
	old := decode
	decode = func([]byte) (image.Image, error) { panic("boom") }
	defer func() { decode = old }()
	if _, err := Thumbnail(encodePNG(t, gradient(10, 10))); err == nil {
		t.Error("want error from panicking decoder")
	}
}

// blockingImage calls block when it is first read, that is, while it is being
// scaled.
type blockingImage struct {
	image.Image
	once  *sync.Once
	block func()
}

func (m blockingImage) At(x, y int) color.Color {
	m.once.Do(m.block)
	return m.Image.At(x, y)
}

// At most 2 large images are in memory at once, from decoding to scaling.
func TestThumbnailLargeConcurrency(t *testing.T) {
	const calls = 8
	for _, c := range []struct {
		name    string
		w, h    uint32
		scaling bool // block while scaling, not while decoding
		want    int64
	}{
		{"large decoding", 4001, 2000, false, 2},
		{"large scaling", 4001, 2000, true, 2},
		{"small decoding", 4000, 2000, false, calls},
		{"small scaling", 4000, 2000, true, calls},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				swapSemaphore(t)
				old := decode
				defer func() { decode = old }()
				var entered atomic.Int64
				release := make(chan struct{})
				block := func() {
					entered.Add(1)
					<-release
				}
				decode = func([]byte) (image.Image, error) {
					m := image.Image(image.NewGray(image.Rect(0, 0, 2, 2)))
					if c.scaling {
						return blockingImage{m, new(sync.Once), block}, nil
					}
					block()
					return m, nil
				}
				var wg sync.WaitGroup
				for range calls {
					wg.Go(func() {
						if _, err := Thumbnail(pngHeader(c.w, c.h)); err != nil {
							t.Error(err)
						}
					})
				}
				synctest.Wait() // every call is done, blocked or waiting its turn
				if n := entered.Load(); n != c.want {
					t.Errorf("%d images at once, want %d", n, c.want)
				}
				close(release)
				wg.Wait()
				if n := entered.Load(); n != calls {
					t.Errorf("%d of %d calls ran", n, calls)
				}
			})
		})
	}
}

// A failing large image gives up its place.
func TestThumbnailLargeReleases(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		swapSemaphore(t)
		old := decode
		defer func() { decode = old }()
		for i := range 10 {
			decode = func([]byte) (image.Image, error) {
				if i%2 == 0 {
					panic("boom")
				}
				return nil, errors.New("bad")
			}
			if _, err := Thumbnail(pngHeader(5000, 5000)); err == nil {
				t.Error("want error")
			}
		}
	})
}

// swapSemaphore replaces the semaphore with one that belongs to the synctest
// bubble of the caller; a wait on it that cannot end fails the test.
func swapSemaphore(t *testing.T) {
	old := largeSlots
	largeSlots = make(chan struct{}, cap(old))
	t.Cleanup(func() { largeSlots = old })
}
