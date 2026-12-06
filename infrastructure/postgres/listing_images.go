package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/trezutil/trezutil/internal/domain"
)

// ListingImageStore is the PostgreSQL implementation of domain.ListingImageStore.
type ListingImageStore struct{ db *sql.DB }

// NewListingImageStore creates a ListingImageStore.
func NewListingImageStore(db *sql.DB) *ListingImageStore { return &ListingImageStore{db: db} }

var _ domain.ListingImageStore = (*ListingImageStore)(nil)

func (s *ListingImageStore) Save(ctx context.Context, id, ownerID, mime string, data []byte) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO listing_images (id, owner_id, mime, size_bytes, data) VALUES ($1,$2,$3,$4,$5)`, id, ownerID, mime, len(data), data); err != nil {
		return fmt.Errorf("save listing image: %w", err)
	}
	return nil
}

func (s *ListingImageStore) Get(ctx context.Context, id string) (string, []byte, error) {
	var mime string
	var data []byte
	err := s.db.QueryRowContext(ctx, `SELECT mime, data FROM listing_images WHERE id=$1`, id).Scan(&mime, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, domain.ErrListingImageNotFound
	}
	return mime, data, err
}
