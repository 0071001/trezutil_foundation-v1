package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/trezutil/trezutil/internal/domain"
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
