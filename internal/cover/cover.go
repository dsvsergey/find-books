// Package cover turns cover images from untrusted book files into small JPEG
// thumbnails. It is safe to call from several goroutines.
package cover

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"

	// Register decoders for the supported input formats.
	_ "image/gif"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	// MaxBytes is the largest accepted encoded image.
	MaxBytes = 20 << 20
	// MaxPixels is the largest accepted decoded image, in pixels.
	MaxPixels = 50_000_000
	// MaxSide is the largest accepted width or height, in pixels: scaling a
	// very long image takes far more memory than its pixels.
	MaxSide = 20_000

	// An image with more pixels is decoded and scaled in one of largeSlots.
	largePixels = 8_000_000

	maxWidth    = 300
	maxHeight   = 450
	jpegQuality = 80
)

// ErrTooLarge means the image exceeds MaxBytes, MaxPixels or MaxSide and
// was not decoded.
var ErrTooLarge = errors.New("cover: image too large")

// largeSlots limits how many large images are in memory at once: decoding one
// may take hundreds of megabytes.
var largeSlots = make(chan struct{}, 2)

// Thumb is an encoded thumbnail.
type Thumb struct {
	MIME          string
	Width, Height int
	Data          []byte
}

// decode is replaced in tests.
var decode = func(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// Thumbnail scales data down to fit 300x450 (never up) and encodes it as JPEG,
// compositing transparency onto white. Limits are checked before decoding.
func Thumbnail(data []byte) (th Thumb, err error) {
	defer func() {
		if r := recover(); r != nil {
			th, err = Thumb{}, fmt.Errorf("cover: decoder panic: %v", r)
		}
	}()
	if len(data) > MaxBytes {
		return Thumb{}, ErrTooLarge
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Thumb{}, fmt.Errorf("cover: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return Thumb{}, errors.New("cover: empty image")
	}
	if cfg.Width > MaxSide || cfg.Height > MaxSide {
		return Thumb{}, ErrTooLarge
	}
	pixels := int64(cfg.Width) * int64(cfg.Height)
	if pixels > MaxPixels {
		return Thumb{}, ErrTooLarge
	}
	if pixels > largePixels {
		largeSlots <- struct{}{}
		defer func() { <-largeSlots }()
	}
	src, err := decode(data)
	if err != nil {
		return Thumb{}, fmt.Errorf("cover: %w", err)
	}
	w, h := fit(src.Bounds().Dx(), src.Bounds().Dy())
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return Thumb{}, fmt.Errorf("cover: %w", err)
	}
	return Thumb{MIME: "image/jpeg", Width: w, Height: h, Data: buf.Bytes()}, nil
}

// fit returns the size of a w x h image scaled to fit the maximum box, never
// enlarged, with each side at least 1.
func fit(w, h int) (int, int) {
	if w <= maxWidth && h <= maxHeight {
		return w, h
	}
	// Compare w/maxWidth with h/maxHeight without floats.
	if int64(w)*maxHeight >= int64(h)*maxWidth {
		return maxWidth, max(1, int((int64(h)*maxWidth+int64(w)/2)/int64(w)))
	}
	return max(1, int((int64(w)*maxHeight+int64(h)/2)/int64(h))), maxHeight
}
