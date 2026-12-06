package whatsapp

import (
	"context"

	"github.com/trezutil/trezutil/internal/application/delivery"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// DeliveryNotices is the delivery engine as the bridge uses it: what to tell people, and a way to say it was told.
type DeliveryNotices interface {
	PendingNotices(ctx context.Context) ([]delivery.Notice, error)
	NoticeSent(ctx context.Context, n delivery.Notice) error
}

// WithDeliveries tells buyers where their parcel stands, and couriers what is waiting for them, on WhatsApp.
func (b *Bridge) WithDeliveries(notices DeliveryNotices) *Bridge {
	b.deliveryNotices = notices
	if b.failedNotices == nil {
		b.failedNotices = map[string]int{}
	}
	return b
}

// NotifyDeliveries sends the notices the delivery engine has pending and returns how many went out. A notice the
// channel refuses (outside WhatsApp's 24-hour window, without a template) is tried a few times then given up; the
// person can always ask "où est ma livraison". It is run periodically, by one caller at a time.
func (b *Bridge) NotifyDeliveries(ctx context.Context) (int, error) {
	if b.deliveryNotices == nil || b.sender == nil {
		return 0, nil
	}
	pending, err := b.deliveryNotices.PendingNotices(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, n := range pending {
		key := "delivery:" + n.Kind + ":" + n.DeliveryID + ":" + string(n.Status) + ":" + n.Phone
		if err := b.sender.SendOutbound(ctx, n.Phone, []whatsappinfra.OutboundMessage{{Type: "text", Text: n.Text}}); err != nil {
			b.failedNotices[key]++
			b.logger.Warn().Err(err).Str("delivery_id", n.DeliveryID).Str("kind", n.Kind).Int("attempt", b.failedNotices[key]).Msg("WhatsApp delivery notice not delivered")
			if b.failedNotices[key] < noticeTries {
				continue
			}
		} else {
			sent++
		}
		delete(b.failedNotices, key)
		if err := b.deliveryNotices.NoticeSent(ctx, n); err != nil {
			return sent, err
		}
	}
	return sent, nil
}

// PhotoFailedText is what a person is told when their photo could not be read.
const PhotoFailedText = "Je n’ai pas pu lire votre photo. Pouvez-vous la renvoyer ?"

// MediaFetcher downloads a picture sent on WhatsApp.
type MediaFetcher interface {
	FetchMedia(ctx context.Context, id, url string) ([]byte, error)
}

// PhotoKeeper keeps a seller's photo and returns its public address.
type PhotoKeeper interface {
	SavePhoto(ctx context.Context, userID string, data []byte) (string, error)
}

// WithPhotos lets sellers publish offers from a photo sent on WhatsApp.
func (b *Bridge) WithPhotos(media MediaFetcher, photos PhotoKeeper) *Bridge {
	b.mediaFetcher, b.photoKeeper = media, photos
	return b
}
