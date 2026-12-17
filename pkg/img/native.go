// SPDX-FileCopyrightText: © 2020 Olivier Meunier <olivier@neokraft.net>
//
// SPDX-License-Identifier: AGPL-3.0-only

package img

import (
	"bytes"
	"errors"
	"image"
	"io"

	"image/gif"  // GIF decoder and encoder
	"image/jpeg" // JPEG decoder and encoder
	"image/png"  // PNG decoder and encoder

	_ "github.com/gen2brain/gav1d/avif" // AVIF decoder
	_ "github.com/sergeymakinen/go-ico" // ICO decoder
	_ "golang.org/x/image/bmp"          // BMP decoder
	_ "golang.org/x/image/tiff"         // TIFF decoder
	_ "golang.org/x/image/webp"         // WEBP decoder

	"github.com/anthonynsimon/bild/transform"
	"golang.org/x/image/riff"
)

func init() {
	AddImageHandler(
		func(r io.Reader) (Image, error) {
			return NewNativeImage(r)
		},
		"image/bmp",
		"image/x-icon",
		"image/vnd.microsoft.icon",
		"image/jpeg",
		"image/png",
		"image/tiff",
		"image/webp",
		"image/avif",
	)
}

// NativeImage is the Image implementation using Go native
// image tools.
type NativeImage struct {
	m           image.Image
	format      string
	lossless    bool
	encFormat   string
	compression ImageCompression
	quality     uint8
}

// NewNativeImage returns a NativeImage instance using Go native image tools.
func NewNativeImage(r io.Reader) (*NativeImage, error) {
	buf := new(bytes.Buffer)
	c, format, err := image.DecodeConfig(io.TeeReader(r, buf))
	if err != nil {
		return nil, err
	}

	// Limit image size to 30Mpx
	if c.Width*c.Height > 30000000 {
		return nil, errors.New("image is too big")
	}

	// Check for lossless webp
	lossless := false
	if format == "webp" {
		lossless = isWebpLossless(bytes.NewReader(buf.Bytes()))
	}

	m, _, err := image.Decode(io.MultiReader(buf, r))
	if err != nil {
		return nil, err
	}

	return &NativeImage{
		m:           m,
		format:      format,
		lossless:    lossless,
		compression: CompressionFast,
		quality:     80,
	}, nil
}

// Image returns the wrapped image instance.
func (im *NativeImage) Image() image.Image {
	return im.m
}

// Close frees the resources used by the image and must be called
// when you're done processing it.
func (im *NativeImage) Close() error {
	im.m = nil
	return nil
}

// Format returns the image format.
func (im *NativeImage) Format() string {
	return im.format
}

// ContentType returns the image mimetype.
func (im *NativeImage) ContentType() string {
	return "image/" + im.format
}

// Width returns the image width.
func (im *NativeImage) Width() uint {
	return uint(im.m.Bounds().Dx())
}

// Height returns the image height.
func (im *NativeImage) Height() uint {
	return uint(im.m.Bounds().Dy())
}

// SetFormat sets the encoding format. When none
// is set, it will use the original format or fallback
// to JPEG.
func (im *NativeImage) SetFormat(f string) error {
	im.encFormat = f
	return nil
}

// SetCompression sets the compression level of PNG encoding.
func (im *NativeImage) SetCompression(c ImageCompression) error {
	im.compression = c
	return nil
}

// SetQuality sets the quality of JEPG encoding.
func (im *NativeImage) SetQuality(q uint8) error {
	im.quality = q
	return nil
}

// Resize resizes the image to the given width and height.
func (im *NativeImage) Resize(w, h uint) error {
	im.m = transform.Resize(im.m, int(w), int(h), transform.Box)
	return nil
}

// Clean is a noop function for this image family.
func (im *NativeImage) Clean() error {
	return nil
}

// Encode encodes the image to an io.Writer.
func (im *NativeImage) Encode(w io.Writer) (string, error) {
	if im.encFormat == "" {
		im.encFormat = im.format
	}

	switch {
	case im.encFormat == "gif":
		m, ok := im.m.(*image.Paletted)
		numColors := 256
		if ok {
			numColors = len(m.Palette)
		}
		return "image/gif", gif.Encode(w, im.m, &gif.Options{
			NumColors: numColors,
		})
	case im.encFormat == "png" || im.format == "ico" || im.lossless ||
		(im.format == "avif" && im.hasTransparency()):
		c := png.BestSpeed
		if im.compression == CompressionBest {
			c = png.BestCompression
		}
		encoder := &png.Encoder{CompressionLevel: c}
		return "image/png", encoder.Encode(w, im.m)
	}

	// Default to jpeg encoding
	return "image/jpeg", jpeg.Encode(w, im.m, &jpeg.Options{Quality: int(im.quality)})
}

type hasOpaque interface {
	Opaque() bool
}

const alphaOpaque uint32 = 0xffff

func (im *NativeImage) hasTransparency() bool {
	if oim, ok := im.m.(hasOpaque); ok {
		// Native [image.Image] types typically implement this method.
		return !oim.Opaque()
	}

	bounds := im.m.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := im.m.At(x, y).RGBA(); alpha < alphaOpaque {
				return true
			}
		}
	}
	return false
}

var (
	webpLossy    = riff.FourCC{'V', 'P', '8', ' '}
	webpLossless = riff.FourCC{'V', 'P', '8', 'L'}
)

// isWebpLossless scans WebP image chunks until the first image frame is found and returns whether
// it uses lossy or lossless compression.
func isWebpLossless(r io.Reader) bool {
	_, riffReader, err := riff.NewReader(r)
	if err != nil {
		return false
	}
	for {
		chunkID, _, _, err := riffReader.Next()
		if err != nil {
			return false
		}
		switch chunkID {
		case webpLossy:
			return false
		case webpLossless:
			return true
		}
	}
}
