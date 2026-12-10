package whatsapp

import (
	"context"

	"github.com/trezutil/trezutil/internal/application/sellerorders"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// SellerNotices is the sellers' paid orders as the bridge uses them.
type SellerNotices interface {
	PendingNotices(ctx context.Context) ([]sellerorders.Notice, error)
	NoticeSent(ctx context.Context, n sellerorders.Notice) error
}

// WithSellerNotices tells sellers about new orders and buyers what the seller answered.
func (b *Bridge) WithSellerNotices(notices SellerNotices) *Bridge {
	b.sellerNotices = notices
	if b.failedNotices == nil {
		b.failedNotices = map[string]int{}
	}
	return b
}

// outbound is a notice as sent: with reply buttons when it offers answers.
func outbound(n sellerorders.Notice) whatsappinfra.OutboundMessage {
	if len(n.Choices) == 0 || !fitButtons(n.Choices) {
		return whatsappinfra.OutboundMessage{Type: "text", Text: n.Text}
	}
	m := whatsappinfra.OutboundMessage{Type: "interactive", InteractiveType: whatsappinfra.OutboundReplyButtons, Body: n.Text}
	for _, c := range n.Choices {
		m.Buttons = append(m.Buttons, whatsappinfra.OutboundButton{ID: whatsappinfra.SayID(c), Title: c})
	}
	return m
}

// NotifySellers sends the pending order notices and returns how many went out. Outside WhatsApp's 24 hours the
// message goes as the delivery template, without buttons: its text names the words to answer. Run by one caller.
func (b *Bridge) NotifySellers(ctx context.Context) (int, error) {
	if b.sellerNotices == nil || b.sender == nil {
		return 0, nil
	}
	pending, err := b.sellerNotices.PendingNotices(ctx)
	if err != nil {
		return 0, err
	}
	keyOf := func(n sellerorders.Notice) string {
		return "seller:" + n.Kind + ":" + n.OrderID + ":" + string(n.Status) + ":" + n.Phone
	}
	sent := 0
	waiting := map[string]bool{} // order and kind with a number still to retry
	var settled []sellerorders.Notice
	for _, n := range pending {
		key := keyOf(n)
		if b.failedNotices["done:"+key] > 0 {
			settled = append(settled, n)
			continue
		}
		err := b.sender.SendOutbound(ctx, n.Phone, []whatsappinfra.OutboundMessage{outbound(n)})
		if err != nil && b.templateSender != nil {
			if _, terr := b.templateSender.SendTemplate(ctx, n.Phone, b.templateName, b.templateLang, []string{n.Text}); terr == nil {
				err = nil
			}
		}
		if err != nil {
			b.failedNotices[key]++
			b.logger.Warn().Err(err).Str("order_id", n.OrderID).Str("kind", n.Kind).Int("attempt", b.failedNotices[key]).Msg("WhatsApp order notice not delivered")
			if b.failedNotices[key] < noticeTries {
				waiting[n.Kind+n.OrderID] = true
				continue
			}
		} else {
			sent++
		}
		delete(b.failedNotices, key)
		b.failedNotices["done:"+key] = 1 // not sent twice while another number is retried
		settled = append(settled, n)
	}
	for _, n := range settled {
		if waiting[n.Kind+n.OrderID] {
			continue
		}
		if err := b.sellerNotices.NoticeSent(ctx, n); err != nil {
			return sent, err
		}
		delete(b.failedNotices, "done:"+keyOf(n))
	}
	return sent, nil
}
