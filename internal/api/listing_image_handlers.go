package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/auth"
)

// ListingImageH handles GET /api/v1/listing-images/{id}: a photo of an offer, public like the offer itself. A photo
// never changes under its address, so it is cached for good.
func ListingImageH(store domain.ListingImageStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		mime, data, err := store.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			if errors.Is(err, domain.ErrListingImageNotFound) {
				http.NotFound(w, r)
				return
			}
			writeFailure(w, "LISTING_IMAGE_FAILED", err)
			return
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		_, _ = w.Write(data)
	}
}

// ImageUploader is what uploading a photo needs: to know the person sells, and to keep the photo.
type ImageUploader interface {
	Target(ctx context.Context, userID string) (*publishing.Target, error)
	SavePhoto(ctx context.Context, userID string, data []byte) (string, error)
}

// UploadListingImageH handles POST /api/v1/listing-images (multipart, field "file"): a seller's photo for an offer.
// It answers {"url": "https://…"}, the address to put in the offer. Only people with a business and a shop may
// upload, and a photo must be a real picture of at most 6 MB (the gateway may allow less).
func UploadListingImageH(up ImageUploader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.RequireUser(w, r)
		if !ok {
			return
		}
		if _, err := up.Target(r.Context(), userID); err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "FORBIDDEN", Message: "Only sellers can upload offer photos"}}, http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, domain.MaxListingImageBytes+(1<<20))
		file, _, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "A photo is expected in the field 'file'"}}, http.StatusBadRequest)
			return
		}
		defer file.Close()
		data, err := io.ReadAll(io.LimitReader(file, domain.MaxListingImageBytes+1))
		if err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_REQUEST", Message: "The photo could not be read"}}, http.StatusBadRequest)
			return
		}
		url, err := up.SavePhoto(r.Context(), userID, data)
		if err != nil {
			if errors.Is(err, domain.ErrInvalidListingImage) {
				writeJSON(w, ErrorResponse{Error: Error{Code: "INVALID_IMAGE", Message: err.Error()}}, http.StatusBadRequest)
				return
			}
			writeFailure(w, "LISTING_IMAGE_FAILED", err)
			return
		}
		writeJSON(w, map[string]string{"url": url}, http.StatusCreated)
	}
}
