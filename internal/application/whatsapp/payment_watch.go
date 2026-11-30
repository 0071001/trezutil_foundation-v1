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

// watchPayment tells the payer how a payment ended, without them having to ask.
// A restart forgets it: "vérifier" in the chat still answers, and the payment
// service settles the order from the provider's webhook.
func (b *Bridge) watchPayment(watch conversation.PaymentWatch, phone string) {
	ctx, cancel := context.WithTimeout(context.Background(), b.watchLength)
	defer cancel()
	ticker := time.NewTicker(b.watchInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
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
		return
	}
}
