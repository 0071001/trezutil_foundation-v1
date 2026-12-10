package whatsapp

import (
	"context"
	"errors"

	"github.com/trezutil/trezutil/internal/application/food"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// FoodNotices is food ordering as the bridge uses it.
type FoodNotices interface {
	PendingNotices(ctx context.Context) ([]food.Notice, error)
	NoticeSent(ctx context.Context, n food.Notice) error
}

// WithFoodNotices tells restaurants about new orders and customers where theirs stands.
func (b *Bridge) WithFoodNotices(notices FoodNotices) *Bridge {
	b.foodNotices = notices
	if b.failedNotices == nil {
		b.failedNotices = map[string]int{}
	}
	return b
}

// NotifyFood sends the pending food notices and returns how many went out. A free message refused outside WhatsApp's
// 24 hours goes as the delivery template (one variable: the sentence) when one is set; after a few failures a notice
// is given up. An order's state is marked announced once each of its notices is sent or given up. Run by one caller
// at a time.
func (b *Bridge) NotifyFood(ctx context.Context) (int, error) {
	if b.foodNotices == nil || b.sender == nil {
		return 0, nil
	}
	pending, err := b.foodNotices.PendingNotices(ctx)
	if err != nil {
		return 0, err
	}
	sent := 0
	waiting := map[string]bool{} // orders with a notice still to retry
	var settled []food.Notice
	for _, n := range pending {
		key := "food:" + n.Kind + ":" + n.OrderID + ":" + string(n.Status)
		if b.failedNotices["done:"+key] > 0 {
			settled = append(settled, n)
			continue
		}
		err := b.sender.SendOutbound(ctx, n.Phone, []whatsappinfra.OutboundMessage{{Type: "text", Text: n.Text}})
		if err != nil && b.templateSender != nil {
			if _, terr := b.templateSender.SendTemplate(ctx, n.Phone, b.templateName, b.templateLang, []string{n.Text}); terr == nil {
				err = nil
			}
		}
		if err != nil {
			b.failedNotices[key]++
			b.logger.Warn().Err(err).Str("order_id", n.OrderID).Str("kind", n.Kind).Int("attempt", b.failedNotices[key]).Msg("WhatsApp food notice not delivered")
			if b.failedNotices[key] < noticeTries {
				waiting[n.OrderID] = true
				continue
			}
		} else {
			sent++
		}
		delete(b.failedNotices, key)
		b.failedNotices["done:"+key] = 1 // not sent twice while another notice of the order is retried
		settled = append(settled, n)
	}
	for _, n := range settled {
		if waiting[n.OrderID] {
			continue
		}
		if err := b.foodNotices.NoticeSent(ctx, n); err != nil {
			return sent, err
		}
		delete(b.failedNotices, "done:food:"+n.Kind+":"+n.OrderID+":"+string(n.Status))
	}
	return sent, nil
}

// Notice sends one message a person asked for (an automation), as the delivery template when the free message is
// refused outside WhatsApp's 24 hours.
func (b *Bridge) Notice(ctx context.Context, phone, text string) error {
	if b.sender == nil || phone == "" {
		return errors.New("no way to write to this person")
	}
	err := b.sender.SendOutbound(ctx, phone, []whatsappinfra.OutboundMessage{{Type: "text", Text: text}})
	if err != nil && b.templateSender != nil {
		if _, terr := b.templateSender.SendTemplate(ctx, phone, b.templateName, b.templateLang, []string{text}); terr == nil {
			return nil
		}
	}
	return err
}
