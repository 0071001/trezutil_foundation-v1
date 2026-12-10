package sellerorders

import (
	"context"
	"fmt"
	"strings"

	"github.com/trezutil/trezutil/internal/domain"
)

// Who is told what. The seller hears of a new order, with buttons to answer; the buyer hears what the seller answered.
// For a delivery, the courier's journey is announced by the delivery engine.

// Notice is one message to send; Choices become reply buttons.
type Notice struct {
	OrderID string
	Status  domain.SellerOrderStatus
	Kind    string // "seller", "buyer" or "reminder"
	Phone   string
	Text    string
	Choices []string
}

// Money writes an amount as people read it.
func Money(minor int64, currency string) string {
	if minor%100 == 0 {
		return fmt.Sprintf("%d %s", minor/100, currency)
	}
	return fmt.Sprintf("%d,%02d %s", minor/100, minor%100, currency)
}

func (s *Service) toSellers(ctx context.Context, o domain.SellerOrder, kind, text string) ([]Notice, error) {
	phones, err := s.repo.SellerPhones(ctx, o.StoreID, o.OrganizationID)
	if err != nil {
		return nil, err
	}
	ref := Ref(o.OrderID)
	var out []Notice
	seen := map[string]bool{}
	for _, phone := range phones {
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, phone)
		if digits == "" || seen[digits] {
			continue
		}
		seen[digits] = true
		out = append(out, Notice{OrderID: o.OrderID, Status: o.Status, Kind: kind, Phone: phone, Text: text,
			Choices: []string{"accepter " + ref, "rupture " + ref, "détails " + ref}})
	}
	return out, nil
}

func (s *Service) notices(ctx context.Context, o domain.SellerOrder) ([]Notice, error) {
	ref := Ref(o.OrderID)
	var buyer string
	if s.opts.Phone != nil {
		buyer = s.opts.Phone(ctx, o.BuyerID)
	}
	toBuyer := func(text string) []Notice {
		if buyer == "" {
			return nil
		}
		return []Notice{{OrderID: o.OrderID, Status: o.Status, Kind: "buyer", Phone: buyer, Text: text}}
	}
	switch o.Status {
	case domain.SellerOrderNew:
		how := "à retirer chez vous"
		if o.HasDelivery {
			how = "à livrer"
		}
		return s.toSellers(ctx, o, "seller", fmt.Sprintf(
			"🔔 Nouvelle commande payée %s : %s. Total %s, %s. Répondez « accepter %s », ou « rupture %s » si vous ne pouvez pas la servir.",
			ref, o.Summary, Money(o.GoodsMinor, o.Currency), how, ref, ref))
	case domain.SellerOrderAccepted:
		text := fmt.Sprintf("✅ Le vendeur a accepté votre commande %s.", ref)
		if o.ReadyWhen != "" {
			text = fmt.Sprintf("✅ Votre commande %s sera prête : %s.", ref, o.ReadyWhen)
		}
		if !o.HasDelivery {
			text += fmt.Sprintf(" Au retrait, montrez le code %s.", s.PickupCode(o.OrderID))
		}
		return toBuyer(text), nil
	case domain.SellerOrderReady:
		if !o.HasDelivery {
			return toBuyer(fmt.Sprintf("📦 Votre commande %s est prête. Allez la retirer et montrez le code %s.", ref, s.PickupCode(o.OrderID))), nil
		}
	case domain.SellerOrderRefused:
		return toBuyer(fmt.Sprintf("Le vendeur ne peut pas servir votre commande %s : %s. Vous êtes remboursé intégralement.", ref, o.Reason)), nil
	}
	return nil, nil
}

// PendingNotices lists the messages not sent yet, reminders included. A state with nothing to say is marked done.
func (s *Service) PendingNotices(ctx context.Context) ([]Notice, error) {
	list, err := s.repo.ToNotify(ctx, 100)
	if err != nil {
		return nil, err
	}
	var out []Notice
	for _, o := range list {
		n, err := s.notices(ctx, o)
		if err != nil {
			return out, err
		}
		if len(n) == 0 {
			if err := s.repo.Notified(ctx, o.OrderID, o.Status); err != nil {
				return out, err
			}
			continue
		}
		out = append(out, n...)
	}
	late, err := s.repo.Unanswered(ctx, s.now().Add(-s.opts.RemindAfter), 50)
	if err != nil {
		return out, err
	}
	for _, o := range late {
		ref := Ref(o.OrderID)
		n, err := s.toSellers(ctx, o, "reminder", fmt.Sprintf(
			"⏰ La commande %s (%s) attend toujours votre réponse. L’acheteur a payé. Répondez « accepter %s » ou « rupture %s ».",
			ref, o.Summary, ref, ref))
		if err != nil {
			return out, err
		}
		if len(n) == 0 {
			if err := s.repo.Reminded(ctx, o.OrderID); err != nil {
				return out, err
			}
		}
		out = append(out, n...)
	}
	return out, nil
}

// NoticeSent records that a notice has gone (or is given up).
func (s *Service) NoticeSent(ctx context.Context, n Notice) error {
	if n.Kind == "reminder" {
		return s.repo.Reminded(ctx, n.OrderID)
	}
	return s.repo.Notified(ctx, n.OrderID, n.Status)
}
