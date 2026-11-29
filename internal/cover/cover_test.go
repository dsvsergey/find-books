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
	"testing"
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
