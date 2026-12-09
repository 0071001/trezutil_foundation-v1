package domain

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // decoders used to check that a file is really a picture
	_ "image/jpeg" //
	_ "image/png"  //
)

// MaxListingImageBytes is the largest photo kept.
const MaxListingImageBytes = 6 << 20

// Bounds on a picture's size in pixels (a 48-megapixel phone photo is 8000 x 6000).
const (
	MaxListingImageSide   = 12000
	MaxListingImagePixels = 60_000_000
)

// ErrListingImageNotFound is returned for an unknown photo.
var ErrListingImageNotFound = errors.New("listing image not found")

// ErrInvalidListingImage is returned for a file that is not a usable picture.
var ErrInvalidListingImage = errors.New("invalid listing image")

// ListingImageStore keeps the photos of offers.
type ListingImageStore interface {
	Save(ctx context.Context, id, ownerID, mime string, data []byte) error
	Get(ctx context.Context, id string) (mime string, data []byte, err error)
}

// CheckListingImage verifies that data is a picture of a kind the site shows, and returns its media type. WebP is
// accepted on its signature (no decoder is linked in); everything else must decode.
func CheckListingImage(data []byte) (string, error) {
	if len(data) == 0 || len(data) > MaxListingImageBytes {
		return "", fmt.Errorf("%w: a photo is at most %d MB", ErrInvalidListingImage, MaxListingImageBytes>>20)
	}
	if len(data) > 12 && bytes.Equal(data[:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
		// No decoder is linked in, so the container is checked as far as it can be: the RIFF length must match the
		// file, the first chunk must be one of WebP's, and the size of the file must fit the limit already applied.
		if !validWebP(data) {
			return "", fmt.Errorf("%w: not a picture", ErrInvalidListingImage)
		}
		return "image/webp", nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: not a picture", ErrInvalidListingImage)
	}
	// A few kilobytes can declare a picture of billions of pixels: whoever opens it (a browser, our resizer) would
	// need gigabytes. The photo flow shrinks to ~700 KB, so real photos are far below these bounds.
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > MaxListingImageSide || cfg.Height > MaxListingImageSide ||
		cfg.Width*cfg.Height > MaxListingImagePixels {
		return "", fmt.Errorf("%w: the picture is too large in pixels", ErrInvalidListingImage)
	}
	switch format {
	case "jpeg":
		return "image/jpeg", nil
	case "png":
		return "image/png", nil
	case "gif":
		return "image/gif", nil
	}
	return "", fmt.Errorf("%w: unsupported format", ErrInvalidListingImage)
}

// validWebP checks the RIFF container: the declared length matches the file and the first chunk is a WebP one.
func validWebP(data []byte) bool {
	if len(data) < 20 {
		return false
	}
	declared := int(data[4]) | int(data[5])<<8 | int(data[6])<<16 | int(data[7])<<24
	if declared+8 != len(data) && declared+9 != len(data) { // a padding byte may follow an odd length
		return false
	}
	switch string(data[12:16]) {
	case "VP8 ", "VP8L", "VP8X":
		return true
	}
	return false
}
