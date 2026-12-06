package conversation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
)

// Choosing the delivery in a chat. Once an order is placed, when the seller delivers, three short questions: delivery
// or pick-up, which zone, the address with a landmark. The fee is shown with the zone and the total before the yes;
// the payment is offered after, for the total with the fee. Nothing is added to the order before the yes.

const (
	shipMode    = "mode"
	shipZone    = "zone"
	shipAddress = "address"
	shipConfirm = "confirm"

	shippingQuestionLife = 30 * time.Minute
)

var (
	wantDeliveryRe = regexp.MustCompile(`(?i)^\s*(?:livraison|livrer|[àa]\s+domicile|delivery|deliver|oui|yes)\b`)
	wantPickupRe   = regexp.MustCompile(`(?i)\b(?:retrait|retirer|r[ée]cup[ée]rer|sur\s+place|pick\s*-?\s*up|collect)\b`)
	yesRe          = regexp.MustCompile(`(?i)^\s*(?:oui|ok|d'accord|confirme[rz]?|yes|yep|c'est\s+bon|valide[rz]?)\s*[.!]*$`)
	changeAddrRe   = regexp.MustCompile(`(?i)\b(?:chang(?:er|e)|modifier|autre|corriger|change)\b`)
)

func (p *ConversationProcessor) shippingReply(cx *domain.ConversationContext, text string, choices ...string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "shipping"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return &ProcessResult{Response: resp, RequiresUserInput: true}
}

// startShipping asks how the goods reach the buyer, when the seller delivers. It reports whether it did, in which
// case the payment is not offered yet.
func (p *ConversationProcessor) startShipping(ctx context.Context, cx *domain.ConversationContext, resp *domain.ConversationResponse, orderID, orgID string, total domain.Money) bool {
	if p.deliveryDesk == nil || resp == nil || orderID == "" || orgID == "" || replyChannelFrom(ctx) != domain.ChannelWhatsApp {
		return false
	}
	opts, err := p.deliveryDesk.Options(ctx, orgID)
	if err != nil || !opts.Offers {
		return false
	}
	cx.Shipping = &domain.ChatShipping{Step: shipMode, OrderID: orderID, OrganizationID: orgID, AmountMinor: total.AmountMinor,
		Currency: strings.ToUpper(total.Currency), UpdatedAt: time.Now().Unix()}
	resp.Text += "\n" + tr(cx.Language, "How do you want to receive it?", "Comment voulez-vous le recevoir ?")
	resp.Metadata["suggestions"] = []string{tr(cx.Language, "Delivery", "Livraison"), tr(cx.Language, "Pick-up", "Retrait chez le vendeur")}
	return true
}

func replyChannelFrom(ctx context.Context) domain.Channel {
	if c, ok := ctx.Value(channelKey{}).(domain.Channel); ok {
		return c
	}
	return ""
}

func (p *ConversationProcessor) saveShipping(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext) {
	if cx.Shipping != nil {
		cx.Shipping.UpdatedAt = time.Now().Unix()
	}
	_ = p.saveContext(ctx, conv.ID, cx)
}

// finishShipping goes on to the payment, for the order's total as it stands now.
func (p *ConversationProcessor) finishShipping(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, text string, amount int64) *ProcessResult {
	s := cx.Shipping
	cx.Shipping = nil
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "shipping"
	if !p.proposePayment(ctx, conv, cx, resp, s.OrderID, s.OrganizationID, domain.NewMoney(amount, s.Currency)) {
		if link := p.payLink(s.OrderID); link != "" {
			resp.Text += "\n" + tr(cx.Language, "Pay it here: ", "Payez-la ici : ") + link
		}
	}
	p.saveShipping(ctx, conv, cx)
	return &ProcessResult{Response: resp, RequiresUserInput: true}
}

// shippingStep reads a message as part of the delivery being chosen. ok is false for a message about something else,
// which drops the question (the order stays, to be paid on the site).
func (p *ConversationProcessor) shippingStep(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest, text string) (*ProcessResult, bool) {
	s := cx.Shipping
	if time.Since(time.Unix(s.UpdatedAt, 0)) > shippingQuestionLife {
		cx.Shipping = nil
		p.saveShipping(ctx, conv, cx)
		return nil, false
	}
	userID := req.Actor.ID
	if laterRe.MatchString(text) {
		order := p.payLink(s.OrderID)
		cx.Shipping = nil
		p.saveShipping(ctx, conv, cx)
		msg := tr(cx.Language, "Alright, your order is kept. Pay it when you are ready.", "D’accord, votre commande est gardée. Payez-la quand vous voulez.")
		if order != "" {
			msg += " " + order
		}
		return p.shippingReply(cx, msg), true
	}
	pickup := func() (*ProcessResult, bool) {
		return p.finishShipping(ctx, conv, cx, tr(cx.Language, "Pick-up at the seller, no delivery fee.", "Retrait chez le vendeur, sans frais de livraison."), s.AmountMinor), true
	}
	switch s.Step {
	case shipMode:
		switch {
		case wantPickupRe.MatchString(text):
			return pickup()
		case wantDeliveryRe.MatchString(text):
			return p.askZone(ctx, conv, cx)
		}
		return p.shippingReply(cx, tr(cx.Language, "Delivery to your door, or pick-up at the seller?", "Livraison chez vous, ou retrait chez le vendeur ?"),
			tr(cx.Language, "Delivery", "Livraison"), tr(cx.Language, "Pick-up", "Retrait chez le vendeur")), true

	case shipZone:
		if wantPickupRe.MatchString(text) {
			return pickup()
		}
		opts, err := p.deliveryDesk.Options(ctx, s.OrganizationID)
		if err != nil || !opts.Offers {
			return pickup()
		}
		zone := pickZone(opts.Zones, s.Zones, text)
		if zone == nil {
			return p.askZone(ctx, conv, cx)
		}
		s.ZoneID, s.ZoneName, s.FeeMinor, s.Step = zone.ID, zone.Name, zone.FeeMinor, shipAddress
		p.saveShipping(ctx, conv, cx)
		return p.shippingReply(cx, fmt.Sprintf(tr(cx.Language,
			"%s: delivery %s.\nWrite the address with a landmark, for example: “Avenue du Commerce 12, near the pharmacy”.",
			"%s : livraison %s.\nÉcrivez l’adresse avec un repère, par exemple : « Avenue du Commerce 12, près de la pharmacie »."),
			zone.Name, formatPrice(float64(zone.FeeMinor)/100, s.Currency))), true

	case shipAddress:
		if wantPickupRe.MatchString(text) {
			return pickup()
		}
		if len(text) < 8 || len(text) > domain.MaxDeliveryAddressLen {
			return p.shippingReply(cx, tr(cx.Language, "Write the full address with a landmark (street, number, what to look for).", "Écrivez l’adresse complète avec un repère (rue, numéro, ce qu’on peut voir à côté).")), true
		}
		s.Address, s.Step = text, shipConfirm
		p.saveShipping(ctx, conv, cx)
		total := s.AmountMinor + s.FeeMinor
		return p.shippingReply(cx, fmt.Sprintf(tr(cx.Language,
			"Delivery to %s (%s):\n%s\nTotal with delivery: %s. Confirm?",
			"Livraison à %s (%s) :\n%s\nTotal avec la livraison : %s. Confirmer ?"),
			s.ZoneName, formatPrice(float64(s.FeeMinor)/100, s.Currency), s.Address, formatPrice(float64(total)/100, s.Currency)),
			tr(cx.Language, "Yes", "Oui"), tr(cx.Language, "Change the address", "Changer l’adresse"), tr(cx.Language, "Pick-up", "Retrait chez le vendeur")), true

	case shipConfirm:
		switch {
		case wantPickupRe.MatchString(text):
			return pickup()
		case yesRe.MatchString(text):
			return p.confirmShipping(ctx, conv, cx, userID)
		case changeAddrRe.MatchString(text):
			s.Step = shipAddress
			p.saveShipping(ctx, conv, cx)
			return p.shippingReply(cx, tr(cx.Language, "Write the new address with a landmark.", "Écrivez la nouvelle adresse avec un repère.")), true
		}
		return p.shippingReply(cx, tr(cx.Language, "Confirm the delivery?", "Confirmer la livraison ?"),
			tr(cx.Language, "Yes", "Oui"), tr(cx.Language, "Change the address", "Changer l’adresse")), true
	}
	cx.Shipping = nil
	return nil, false
}

func (p *ConversationProcessor) askZone(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext) (*ProcessResult, bool) {
	s := cx.Shipping
	opts, err := p.deliveryDesk.Options(ctx, s.OrganizationID)
	if err != nil || !opts.Offers {
		return p.finishShipping(ctx, conv, cx, tr(cx.Language, "This seller does not deliver: pick-up at the seller.", "Ce vendeur ne livre pas : retrait chez le vendeur."), s.AmountMinor), true
	}
	s.Step, s.Zones = shipZone, nil
	var lines, choices []string
	for i, z := range opts.Zones {
		if i == 10 {
			break
		}
		s.Zones = append(s.Zones, z.ID)
		lines = append(lines, fmt.Sprintf("%d. %s — %s", i+1, z.Name, formatPrice(float64(z.FeeMinor)/100, z.Currency)))
		choices = append(choices, z.Name)
	}
	p.saveShipping(ctx, conv, cx)
	return p.shippingReply(cx, tr(cx.Language, "Which zone?\n", "Dans quelle zone ?\n")+strings.Join(lines, "\n")+"\n"+tr(cx.Language, "Write its number or its name.", "Écrivez son numéro ou son nom."), choices...), true
}

// pickZone finds the zone an answer names: its number in the list shown, or its name.
func pickZone(zones []*domain.DeliveryZone, shown []string, text string) *domain.DeliveryZone {
	if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && n >= 1 && n <= len(shown) {
		for _, z := range zones {
			if z.ID == shown[n-1] {
				return z
			}
		}
	}
	text = strings.ToLower(strings.TrimSpace(text))
	var found *domain.DeliveryZone
	for _, z := range zones {
		name := strings.ToLower(z.Name)
		if name == text {
			return z
		}
		if text != "" && (strings.Contains(text, name) || strings.Contains(name, text)) {
			if found != nil {
				return nil // two zones fit: ask again rather than guess
			}
			found = z
		}
	}
	return found
}

func (p *ConversationProcessor) confirmShipping(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, userID string) (*ProcessResult, bool) {
	s := cx.Shipping
	name, phone := "Client", ""
	if u := p.customer(ctx, userID); u != nil {
		phone = u.Phone
		if n := strings.TrimSpace(u.DisplayName); n != "" && n != unnamedCustomer {
			name = n
		}
	}
	order, _, err := p.deliveryDesk.Attach(ctx, userID, s.OrderID, delivery.PlaceInput{ZoneID: s.ZoneID, Address: s.Address, ReceiverName: name, ReceiverPhone: phone})
	if err != nil {
		if errors.Is(err, domain.ErrDeliveryNotOffered) {
			cx.Shipping = nil
			return p.shippingReply(cx, tr(cx.Language, "This seller no longer delivers there. Pick-up at the seller, or another zone?", "Ce vendeur ne livre plus à cet endroit. Retrait chez le vendeur, ou une autre zone ?")), true
		}
		return p.shippingReply(cx, tr(cx.Language, "I could not add the delivery. Try again, or choose pick-up.", "Je n’ai pas pu ajouter la livraison. Réessayez, ou choisissez le retrait."),
			tr(cx.Language, "Yes", "Oui"), tr(cx.Language, "Pick-up", "Retrait chez le vendeur")), true
	}
	text := fmt.Sprintf(tr(cx.Language, "Delivery added: %s, %s.", "Livraison ajoutée : %s, %s."), s.ZoneName, s.Address)
	return p.finishShipping(ctx, conv, cx, text, order.TotalAmount.AmountMinor), true
}
