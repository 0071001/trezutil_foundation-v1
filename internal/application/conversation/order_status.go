package conversation

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/trezutil/trezutil/internal/domain"
)

// "Where is my order?" is answered from the person's stored orders. It is read here, before any interpretation: the
// words of the question ("commande", "order") otherwise read as a wish to buy, and no model is needed to answer it.

// CustomerOrders lists a customer's own orders, newest first.
type CustomerOrders interface {
	FindByCustomerID(ctx context.Context, customerID string, limit, offset int) ([]*domain.Order, error)
}

const shownOrders = 5

var (
	// The person's own orders, and a way of asking after them.
	ownOrderRe = regexp.MustCompile(`(?i)\b(?:ma|mes|mon|my)\s+(?:(?:derni[èe]res?|pr[ée]c[ée]dentes?|last|latest|recent)\s+)?(?:commandes?|colis|orders?|achats?|package|parcel)\b`)
	trackingRe = regexp.MustCompile(`(?i)(?:\b(?:suivi|suivre|statut|status|[ée]tat|historique|voir|vois|montre\w*|affiche\w*|consulter|track\w*|show|where|quand|when|arrive\w*|livr[ée]\w*)\b|(?:^|\s)o[uù]\s+(?:en\s+)?(?:est|sont)\b|[ée]tat\s)`)
	// A cancellation or a new purchase is not a question about an order.
	changeOrderRe = regexp.MustCompile(`(?i)\b(?:annul\w*|cancel\w*|modifi\w*|change\w*|rembours\w*|refund\w*|passer|nouvelle|new)\b`)
	cancelOrderRe = regexp.MustCompile(`\b(?:commandes?|orders?|achats?)\b`)
	// The list asked for by itself: "mes commandes".
	bareOrdersRe = regexp.MustCompile(`(?i)^\s*(?:(?:bonjour|salut|hello|hi)[\s,!]+)?(?:mes|my)\s+(?:commandes|achats|orders)\s*[?.!]*\s*$`)
)

// asksOrderStatus reports whether a message asks after the person's orders.
func asksOrderStatus(text string) bool {
	if bareOrdersRe.MatchString(text) {
		return true
	}
	return ownOrderRe.MatchString(text) && trackingRe.MatchString(text) && !changeOrderRe.MatchString(text)
}

var orderStatusWords = map[domain.OrderStatus][2]string{
	domain.OrderStatusDraft:               {"not paid yet", "pas encore payée"},
	domain.OrderStatusPendingPayment:      {"waiting for payment", "en attente de paiement"},
	domain.OrderStatusPaid:                {"paid, waiting for the seller", "payée, en attente du vendeur"},
	domain.OrderStatusConfirmed:           {"confirmed by the seller", "confirmée par le vendeur"},
	domain.OrderStatusProcessing:          {"being prepared", "en préparation"},
	domain.OrderStatusReadyForFulfillment: {"ready", "prête"},
	domain.OrderStatusFulfilled:           {"delivered", "livrée"},
	domain.OrderStatusCompleted:           {"completed", "terminée"},
	domain.OrderStatusCancelled:           {"cancelled", "annulée"},
	domain.OrderStatusRefunded:            {"refunded", "remboursée"},
	domain.OrderStatusDisputed:            {"in dispute", "en litige"},
	domain.OrderStatusExpired:             {"expired", "expirée"},
}

func orderLine(lang string, n int, order *domain.Order) string {
	title := tr(lang, "Order", "Commande")
	if len(order.Items) > 0 && order.Items[0] != nil && order.Items[0].Title != "" {
		title = order.Items[0].Title
		if utf8.RuneCountInString(title) > 60 {
			title = string([]rune(title)[:59]) + "…"
		}
		if order.Items[0].Quantity > 1 {
			title = fmt.Sprintf("%d × %s", order.Items[0].Quantity, title)
		}
		if more := len(order.Items) - 1; more > 0 {
			title += fmt.Sprintf(" (+%d)", more)
		}
	}
	state := string(order.Status)
	if words, ok := orderStatusWords[order.Status]; ok {
		state = tr(lang, words[0], words[1])
	}
	ref := order.ID
	if len(ref) > 8 {
		ref = ref[:8]
	}
	currency := order.TotalAmount.Currency
	if currency == "" {
		currency = order.Currency
	}
	return fmt.Sprintf("%d. %s — %s — %s (%s %s)", n, title,
		formatPrice(float64(order.TotalAmount.AmountMinor)/100, strings.ToUpper(currency)), state, tr(lang, "ref", "réf."), ref)
}

// orderStatus answers a question about the person's orders. handled is false for any other message.
func (p *ConversationProcessor) orderStatus(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.orders == nil || !asksOrderStatus(req.MessageText) {
		return nil, false
	}
	reply := func(text string) (*ProcessResult, bool) {
		// The subject changed: a question that was waiting is dropped. A payment under way is kept.
		if cx.HasMissingParameters() {
			cx.MissingParameters, cx.PendingAction = nil, nil
		}
		cx.CurrentIntent = nil
		_ = p.saveContext(ctx, conv.ID, cx)
		resp := domain.NewConversationResponse(text, cx.Language)
		resp.Metadata["source"] = "order_status"
		return &ProcessResult{ConversationID: conv.ID, Response: resp}, true
	}
	if !req.Actor.IsAuthenticated() {
		return reply(tr(cx.Language, "Sign in with your phone number to see your orders.", "Connectez-vous avec votre numéro de téléphone pour voir vos commandes."))
	}
	orders, err := p.orders.FindByCustomerID(ctx, req.Actor.ID, shownOrders, 0)
	if err != nil {
		p.logger.Error().Err(err).Str("conversation_id", conv.ID).Msg("Failed to read the customer's orders")
		return reply(tr(cx.Language, "I can't read your orders right now. Nothing was changed; please try again in a moment.", "Je n’arrive pas à lire vos commandes pour le moment. Rien n’a été modifié ; réessayez dans un instant."))
	}
	if len(orders) == 0 {
		return reply(tr(cx.Language, "You have no order yet on this account. What are you looking for?", "Vous n’avez pas encore de commande sur ce compte. Que cherchez-vous ?"))
	}
	lines := []string{tr(cx.Language, "Your latest orders:", "Vos dernières commandes :")}
	for i, order := range orders {
		if order != nil {
			lines = append(lines, orderLine(cx.Language, i+1, order))
		}
	}
	if p.webURL != "" {
		lines = append(lines, tr(cx.Language, "Details:", "Détails :"), p.webURL+"/purchases")
	}
	return reply(strings.Join(lines, "\n"))
}
