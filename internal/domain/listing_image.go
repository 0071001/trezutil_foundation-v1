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
		return "image/webp", nil
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("%w: not a picture", ErrInvalidListingImage)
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
