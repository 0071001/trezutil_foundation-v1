package whatsapp

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// How often a waiting payment is read back, and for how long.
const (
	defaultWatchInterval = 6 * time.Second
	defaultWatchLength   = 5 * time.Minute
)

// watchedPayment takes the payment a reply asks to be followed out of it.
func watchedPayment(response *domain.ConversationResponse) (conversation.PaymentWatch, bool) {
	if response == nil {
		return conversation.PaymentWatch{}, false
	}
	watch, ok := response.Metadata[conversation.PaymentWatchKey].(conversation.PaymentWatch)
	delete(response.Metadata, conversation.PaymentWatchKey)
	return watch, ok
}

// noticeMaxAge is how long after a payment was asked for a restarted service still reports its outcome.
const noticeMaxAge = 24 * time.Hour

// follow records the notice owed for a payment and starts watching it.
func (b *Bridge) follow(ctx context.Context, watch conversation.PaymentWatch, phone string) {
	if b.notices != nil {
		if err := b.notices.Save(ctx, domain.PaymentNotice{PaymentID: watch.PaymentID, UserID: watch.UserID, OrganizationID: watch.OrganizationID,
			OrderID: watch.OrderID, Phone: phone, Language: watch.Language}); err != nil {
			b.logger.Warn().Err(err).Str("payment_id", watch.PaymentID).Msg("WhatsApp payment notice not recorded: a restart would forget it")
		}
	}
	go b.watchPayment(watch, phone)
}

// ResumePaymentWatches watches again the payments whose outcome had not been reported when the service stopped.
func (b *Bridge) ResumePaymentWatches(ctx context.Context) error {
	if b.notices == nil || b.payments == nil || b.sender == nil {
		return nil
	}
	pending, err := b.notices.Pending(ctx, noticeMaxAge)
	if err != nil {
		return err
	}
	for _, n := range pending {
		go b.watchPayment(conversation.PaymentWatch{UserID: n.UserID, OrganizationID: n.OrganizationID, OrderID: n.OrderID,
			PaymentID: n.PaymentID, Language: n.Language}, n.Phone)
	}
	if len(pending) > 0 {
		b.logger.Info().Int("payments", len(pending)).Msg("WhatsApp payment watches resumed")
	}
	return nil
}

func (b *Bridge) forget(paymentID string) {
	if b.notices == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := b.notices.Delete(ctx, paymentID); err != nil {
		b.logger.Warn().Err(err).Str("payment_id", paymentID).Msg("WhatsApp payment notice not removed")
	}
}

// watchPayment tells the payer how a payment ended, without them having to ask. When it gives up, "vérifier" in the
// chat still answers, and the payment service settles the order from the provider's webhook.
func (b *Bridge) watchPayment(watch conversation.PaymentWatch, phone string) {
	ctx, cancel := context.WithTimeout(context.Background(), b.watchLength)
	defer cancel()
	ticker := time.NewTicker(b.watchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			b.forget(watch.PaymentID)
			return
		case <-ticker.C:
		}
		payment, err := b.payments.Status(ctx, watch.UserID, watch.OrganizationID, watch.PaymentID)
		if err != nil || (!payment.Paid() && !payment.Refused()) {
			continue
		}
		fr := strings.HasPrefix(strings.ToLower(watch.Language), "fr")
		text := "The payment didn't go through: it was refused, cancelled or not approved in time. Write “pay” to try again."
		if fr {
			text = "Le paiement n’a pas abouti : il a été refusé, annulé ou n’a pas été validé à temps. Écrivez « payer » pour réessayer."
		}
		if payment.Paid() {
			text = "Payment received ✅ Thank you!"
			if fr {
				text = "Paiement reçu ✅ Merci !"
			}
			if b.webURL != "" {
				text += "\n" + b.webURL + "/purchases/" + url.PathEscape(watch.OrderID)
			}
		}
		if err := b.sender.SendOutbound(ctx, phone, []whatsappinfra.OutboundMessage{{Type: "text", Text: text}}); err != nil {
			b.logger.Warn().Err(err).Str("payment_id", watch.PaymentID).Msg("WhatsApp payment notice not delivered")
		}
		// Forgotten only once sent (or refused by the channel): a stop in between says it twice rather than never.
		b.forget(watch.PaymentID)
		return
	}
}
