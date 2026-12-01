package whatsapp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/application/negotiation"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// Telling a buyer who negotiates from WhatsApp that suppliers have answered. WhatsApp accepts a free message only
// within 24 hours of the person's last one; after that the send is refused and "mes négociations" still answers.

// NegotiationReader reads one of a buyer's negotiations.
type NegotiationReader interface {
	Get(ctx context.Context, buyerID, id string) (*negotiation.Snapshot, error)
}

const (
	// negotiationFollowed is how long a negotiation is reported on, beyond its longest deadline and decision time.
	negotiationFollowed = 30 * 24 * time.Hour
	// noticeTries is how many times a notice the channel refuses is tried before it is given up.
	noticeTries = 5
)

// WithNegotiations reports to the buyer, on WhatsApp, the answers to negotiations started there.
func (b *Bridge) WithNegotiations(reader NegotiationReader, notices domain.NegotiationNoticeStore) *Bridge {
	b.negotiations, b.negotiationNotices = reader, notices
	b.failedNotices = map[string]int{}
	return b
}

// watchedNegotiation takes the negotiation a reply asks to be followed out of it.
func watchedNegotiation(response *domain.ConversationResponse) (conversation.NegotiationWatch, bool) {
	if response == nil {
		return conversation.NegotiationWatch{}, false
	}
	watch, ok := response.Metadata[conversation.NegotiationWatchKey].(conversation.NegotiationWatch)
	delete(response.Metadata, conversation.NegotiationWatchKey)
	return watch, ok
}

func (b *Bridge) followNegotiation(ctx context.Context, watch conversation.NegotiationWatch, phone string) {
	if b.negotiationNotices == nil {
		return
	}
	if err := b.negotiationNotices.Save(ctx, domain.NegotiationNotice{NegotiationID: watch.NegotiationID, UserID: watch.UserID, Phone: phone, Language: watch.Language}); err != nil {
		b.logger.Warn().Err(err).Str("negotiation_id", watch.NegotiationID).Msg("Negotiation not followed: the buyer will have to ask")
	}
}

// stopAlerts stops the alerts when a reply asks for it.
func (b *Bridge) stopAlerts(ctx context.Context, response *domain.ConversationResponse) {
	if response == nil {
		return
	}
	userID, ok := response.Metadata[conversation.StopAlertsKey].(string)
	delete(response.Metadata, conversation.StopAlertsKey)
	if !ok || b.negotiationNotices == nil {
		return
	}
	if err := b.negotiationNotices.DeleteForUser(ctx, userID); err != nil {
		b.logger.Warn().Err(err).Str("user_id", userID).Msg("Negotiation alerts not stopped")
	}
}

// negotiationNews is what the buyer has not been told yet, as lines, with the names to remember once told.
func negotiationNews(snap *negotiation.Snapshot, lang string, seen []string) (lines []string, told []string) {
	fr := strings.HasPrefix(strings.ToLower(lang), "fr")
	word := func(en, french string) string {
		if fr {
			return french
		}
		return en
	}
	known := map[string]bool{}
	for _, s := range seen {
		known[s] = true
	}
	n := snap.Negotiation
	decide := false
	for _, p := range snap.Participants {
		name := p.SupplierName
		if name == "" {
			name = word("A supplier", "Un fournisseur")
		}
		if offer := snap.OpenOffer(p.ID, negotiation.AuthorSupplier); offer != nil && n.Status.Open() && p.Status.Active() && !known["offer:"+offer.ID] {
			line := fmt.Sprintf(word("%s offers %s per unit for %d × “%s”", "%s propose %s l’unité pour %d × « %s »"),
				name, negotiation.Money(offer.UnitMinor, n.Currency), offer.Quantity, p.ListingTitle)
			if offer.DeliveryDays != nil {
				line += fmt.Sprintf(word(", delivery %d d", ", livraison %d j"), *offer.DeliveryDays)
			}
			if counter := snap.OpenOffer(p.ID, negotiation.AuthorBuyer); counter != nil {
				line += fmt.Sprintf(word(". Trezutil countered at %s for you", ". Trezutil a contre-proposé %s pour vous"), negotiation.Money(counter.UnitMinor, n.Currency))
			}
			lines = append(lines, line+".")
			told = append(told, "offer:"+offer.ID)
			decide = true
		}
		if p.Status == negotiation.PDeclined && !known["declined:"+p.ID] {
			lines = append(lines, fmt.Sprintf(word("%s makes no offer for “%s”.", "%s ne fait pas d’offre pour « %s »."), name, p.ListingTitle))
			told = append(told, "declined:"+p.ID)
		}
	}
	if n.Status == negotiation.StatusExpired && !known["expired"] {
		lines = append(lines, fmt.Sprintf(word("Your request for %d × “%s” has expired. Nothing was ordered.", "Votre demande pour %d × « %s » a expiré. Rien n’a été commandé."), n.Quantity, n.Title))
		told = append(told, "expired")
	}
	if decide {
		lines = append(lines, word("Write “my negotiations” to accept, refuse or counter.", "Écrivez « mes négociations » pour accepter, refuser ou contre-proposer."))
	}
	return lines, told
}

// NotifyNegotiations tells the buyers followed what is new, and stops following the negotiations that are over. It
// returns how many messages were sent. It is run periodically, by one caller at a time.
func (b *Bridge) NotifyNegotiations(ctx context.Context) (int, error) {
	if b.negotiations == nil || b.negotiationNotices == nil || b.sender == nil {
		return 0, nil
	}
	pending, err := b.negotiationNotices.Pending(ctx, negotiationFollowed)
	if err != nil {
		return 0, err
	}
	sent := 0
	for _, notice := range pending {
		snap, err := b.negotiations.Get(ctx, notice.UserID, notice.NegotiationID)
		if errors.Is(err, negotiation.ErrNotFound) {
			_ = b.negotiationNotices.Delete(ctx, notice.NegotiationID)
			continue
		}
		if err != nil {
			b.logger.Warn().Err(err).Str("negotiation_id", notice.NegotiationID).Msg("Followed negotiation not read")
			continue
		}
		lines, told := negotiationNews(snap, notice.Language, notice.Seen)
		if len(lines) > 0 {
			err := b.sender.SendOutbound(ctx, notice.Phone, []whatsappinfra.OutboundMessage{{Type: "text", Text: strings.Join(lines, "\n")}})
			if err != nil {
				b.failedNotices[notice.NegotiationID]++
				b.logger.Warn().Err(err).Str("negotiation_id", notice.NegotiationID).Int("attempt", b.failedNotices[notice.NegotiationID]).Msg("WhatsApp negotiation notice not delivered")
				if b.failedNotices[notice.NegotiationID] < noticeTries {
					continue
				}
			} else {
				sent++
			}
			delete(b.failedNotices, notice.NegotiationID)
			if err := b.negotiationNotices.MarkSeen(ctx, notice.NegotiationID, append(notice.Seen, told...)); err != nil {
				return sent, err
			}
		}
		if !snap.Negotiation.Status.Open() {
			_ = b.negotiationNotices.Delete(ctx, notice.NegotiationID)
		}
	}
	return sent, nil
}
