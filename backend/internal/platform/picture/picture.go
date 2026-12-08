// Package picture turns an uploaded picture into a small square JPEG: the
// centre square, scaled, on white. Only pixels survive: no EXIF (location,
// camera), no comments, no polyglot tricks. Profile pictures (D-49) and
// classroom icons (D-167) use it.
package picture

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif" // decoders for uploads
	"image/jpeg"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const maxPixels = 40_000_000 // refuse decompression bombs before decoding

var (
	// ErrFormat: not a PNG, JPEG, GIF or WebP picture.
	ErrFormat = errors.New("not a PNG, JPEG, WebP or GIF picture")
	// ErrPixels: wider or taller than 8000 pixels, or too many of them.
	ErrPixels = errors.New("picture too large")

	allowed = map[string]bool{"png": true, "jpeg": true, "gif": true, "webp": true}
)

// Square decodes data and re-encodes its centre square as a size×size JPEG.
func Square(data []byte, size int) ([]byte, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || !allowed[format] {
		return nil, ErrFormat
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8000 || cfg.Height > 8000 || cfg.Width*cfg.Height > maxPixels {
		return nil, ErrPixels
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, ErrFormat
	}
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	crop := image.Rect(b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2, 0, 0)
	crop.Max = crop.Min.Add(image.Pt(side, side))
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, crop, xdraw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, dst, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
