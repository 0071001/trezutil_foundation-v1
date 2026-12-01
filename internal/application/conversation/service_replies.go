package conversation

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// What a person writes about their payments, orders, bookings, refunds, data, or to reach someone, is answered from the
// stored records with fixed words. It is read before any interpretation: without it "j'ai payé" or "je n'ai pas reçu ma
// commande" read as a wish to buy. A message is never taken as proof of a payment.

// CustomerReservations lists a customer's own bookings, latest start first.
type CustomerReservations interface {
	FindByCustomerID(ctx context.Context, customerID string, limit, offset int) ([]*domain.Reservation, error)
}

type serviceTopic int

const (
	topicNone serviceTopic = iota
	topicPaymentClaim
	topicPayOrder
	topicOrderProblem
	topicRefund
	topicReservations
	topicHuman
	topicData
	topicThanks
	topicGoodbye
	topicNegotiate
	topicStop
	topicPrice
)

var (
	paymentClaimRe = regexp.MustCompile(`(?i)\bj'ai (?:d[ée]j[àa] |bien )?(?:pay[ée]|r[ée]gl[ée])|\bi(?:'ve| have)? (?:already )?paid\b|\b(?:mon )?paiement (?:a |est )?(?:[ée]chou[ée]|refus[ée]|bloqu[ée])|\bpaiement (?:ne passe pas|n'a pas (?:march[ée]|abouti|fonctionn[ée]))|\bpayment (?:failed|did not go through|didn't go through)\b|\b(?:argent|montant) (?:a [ée]t[ée] )?(?:d[ée]bit[ée]|retir[ée]|pr[ée]lev[ée])`)
	payOrderRe     = regexp.MustCompile(`(?i)\b(?:payer|r[ée]gler|pay) (?:ma|la|cette|mes|my|the|this) (?:derni[èe]re |last )?(?:commandes?|orders?)\b|\bcombien (?:est-ce que )?(?:je )?dois(?:[- ]je)? payer\b|\bcombien je dois\b|\bhow much do i (?:owe|have to pay)\b`)
	orderProblemRe = regexp.MustCompile(`(?i)\b(?:pas|jamais) (?:encore )?re[çc]u (?:ma|la|mon) (?:commande|livraison|colis)\b|\bprobl[èe]me (?:avec|sur|de) (?:ma|la|mon) (?:commande|livraison|colis|paiement|r[ée]servation)\b|\b(?:haven't|have not|never) received (?:my|the) (?:order|parcel|package)\b|\bproblem with (?:my|the) (?:order|delivery|payment|booking)\b`)
	refundRe       = regexp.MustCompile(`(?i)\brembours(?:ements?\b|er\b|ez\b|e?z?-moi\b|[ée]e?s?(?:$|[\s.,!?])|e(?:$|[\s.,!?]))|\brefunds?\b`)
	ownBookingRe   = regexp.MustCompile(`(?i)\b(?:ma|mes|my)\s+(?:derni[èe]res?\s+|last\s+)?(?:r[ée]servations?|reservations?|bookings?)\b`)
	bareBookingRe  = regexp.MustCompile(`(?i)^\s*(?:mes|my)\s+(?:r[ée]servations|reservations|bookings)\s*[?.!]*\s*$`)
	humanRe        = regexp.MustCompile(`(?i)\b(?:parler|discuter|[ée]crire|contacter|joindre|appeler|talk|speak)\b[^.?!]{0,20}?\b(?:conseill[èe]re?|humaine?|service client[èe]?\w*|support|assistance|quelqu'un|personne r[ée]elle|(?:a|an) (?:human|person|advisor|agent)|someone)(?:$|[\s.,!?])|^\s*(?:service client[èe]?\w*|support|conseill[èe]re?|un humain|human agent)\s*[?.!]*\s*$`)
	dataRe         = regexp.MustCompile(`(?i)\b(?:supprim\w*|effac\w*|delete|erase)\b[^.?!]{0,25}?\b(?:mes donn[ée]es|mon compte|mes informations|my (?:data|account|information))`)
	negotiateRe    = regexp.MustCompile(`(?i)\bn[ée]goci(?:e|es|er|ez|ons|ation)(?:$|[\s.,!?])|\bnegotiat(?:e|ion)\b|\bmarchander\b|\bhaggle\b`)
	stopRe         = regexp.MustCompile(`(?i)^\s*(?:stop|arr[êe]te(?:z|r)?|d[ée]sabonn(?:ez-moi|er|ement)|unsubscribe)\s*[.!]*\s*$`)
	priceRe        = regexp.MustCompile(`(?i)^\s*(?:c'est )?(?:combien(?: [çc]a co[ûu]te| co[ûu]te[- ]t[- ]il)?|(?:quel (?:est )?)?(?:le |son )?prix|how much(?: is it)?)\s*\??\s*$`)
	thanksRe       = regexp.MustCompile(`(?i)^\s*(?:ok[\s,]+)?(?:merci(?:\s+(?:beaucoup|bien|infiniment))?|thanks?(?:\s+you)?(?:\s+very much)?|melesi)\s*[.!👍🙏]*\s*$`)
	goodbyeRe      = regexp.MustCompile(`(?i)^\s*(?:au revoir|[àa] bient[ôo]t|bonne (?:journ[ée]e|soir[ée]e|nuit)|bye|goodbye|see you)\s*[.!👋]*\s*$`)
)

// serviceTopicOf reads what a message is about, among the topics answered here.
func serviceTopicOf(text string) serviceTopic {
	text = strings.ReplaceAll(text, "’", "'")
	switch {
	case dataRe.MatchString(text):
		return topicData
	case refundRe.MatchString(text) && !searchVerbRe.MatchString(text):
		return topicRefund
	case humanRe.MatchString(text):
		return topicHuman
	case payOrderRe.MatchString(text):
		return topicPayOrder
	case orderProblemRe.MatchString(text):
		return topicOrderProblem
	case paymentClaimRe.MatchString(text):
		return topicPaymentClaim
	case bareBookingRe.MatchString(text) || (ownBookingRe.MatchString(text) && trackingRe.MatchString(text) && !changeOrderRe.MatchString(text)):
		return topicReservations
	case negotiateRe.MatchString(text) && !searchVerbRe.MatchString(text):
		return topicNegotiate
	case stopRe.MatchString(text):
		return topicStop
	case priceRe.MatchString(text):
		return topicPrice
	case thanksRe.MatchString(text):
		return topicThanks
	case goodbyeRe.MatchString(text):
		return topicGoodbye
	}
	return topicNone
}

// contactLine says where a person can be reached, when the operator has configured it.
func (p *ConversationProcessor) contactLine(lang string) string {
	if p.supportContact == "" {
		return tr(lang, "I can't pass this conversation to a person yet.", "Je ne peux pas encore transférer cette conversation à un conseiller.")
	}
	return fmt.Sprintf(tr(lang, "To reach a person from the Trezutil team: %s", "Pour joindre une personne de l’équipe Trezutil : %s"), p.supportContact)
}

// recentOrders is the person's latest orders as lines, or one sentence saying why there are none to show.
func (p *ConversationProcessor) recentOrders(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, actorID string) ([]*domain.Order, string) {
	if p.orders == nil {
		return nil, ""
	}
	orders, err := p.orders.FindByCustomerID(ctx, actorID, shownOrders, 0)
	if err != nil {
		p.logger.Error().Err(err).Str("conversation_id", conv.ID).Msg("Failed to read the customer's orders")
		return nil, tr(cx.Language, "I can't read your orders right now. Nothing was changed; please try again in a moment.", "Je n’arrive pas à lire vos commandes pour le moment. Rien n’a été modifié ; réessayez dans un instant.")
	}
	if len(orders) == 0 {
		return nil, tr(cx.Language, "You have no order yet on this account.", "Vous n’avez pas encore de commande sur ce compte.")
	}
	lines := []string{tr(cx.Language, "What is recorded:", "Voici ce qui est enregistré :")}
	for i, order := range orders {
		if order != nil {
			lines = append(lines, orderLine(cx.Language, i+1, order))
		}
	}
	if p.webURL != "" {
		lines = append(lines, tr(cx.Language, "Details:", "Détails :"), p.webURL+"/purchases")
	}
	return orders, strings.Join(lines, "\n")
}

var bookingStatusWords = map[domain.ReservationStatus][2]string{
	domain.ReservationStatusPending:   {"waiting for confirmation", "en attente de confirmation"},
	domain.ReservationStatusConfirmed: {"confirmed", "confirmée"},
	domain.ReservationStatusCompleted: {"completed", "terminée"},
	domain.ReservationStatusCancelled: {"cancelled", "annulée"},
}

func bookingLine(lang string, n int, r *domain.Reservation) string {
	title := tr(lang, "Booking", "Réservation")
	price := ""
	if s := r.PricingSnapshot; s != nil {
		if len(s.ItemizedBreakdown) > 0 && s.ItemizedBreakdown[0].Title != "" {
			title = s.ItemizedBreakdown[0].Title
		}
		if s.TotalAmount.AmountMinor > 0 && s.TotalAmount.Currency != "" {
			price = " — " + formatPrice(float64(s.TotalAmount.AmountMinor)/100, strings.ToUpper(s.TotalAmount.Currency))
		}
	}
	state := string(r.Status)
	if words, ok := bookingStatusWords[r.Status]; ok {
		state = tr(lang, words[0], words[1])
	}
	ref := r.ID
	if len(ref) > 8 {
		ref = ref[:8]
	}
	when := time.Unix(r.StartAt, 0).In(platformZone).Format("02/01/2006 15:04")
	return fmt.Sprintf("%d. %s — %s%s — %s (%s %s)", n, title, when, price, state, tr(lang, "ref", "réf."), ref)
}

// The reference shown in lists: the first eight characters of the identifier.
var shortRefRe = regexp.MustCompile(`\b[0-9a-f]{8}\b`)

// ownRecords is the person's orders or bookings, as asked for by a missing "order_id" or "reservation_id".
func (p *ConversationProcessor) ownRecords(ctx context.Context, lang, actorID, name string) (ids, lines []string) {
	switch {
	case name == "order_id" && p.orders != nil:
		orders, err := p.orders.FindByCustomerID(ctx, actorID, shownOrders, 0)
		if err != nil {
			return nil, nil
		}
		for i, order := range orders {
			if order != nil {
				ids, lines = append(ids, order.ID), append(lines, orderLine(lang, i+1, order))
			}
		}
	case name == "reservation_id" && p.reservations != nil:
		bookings, err := p.reservations.FindByCustomerID(ctx, actorID, shownOrders, 0)
		if err != nil {
			return nil, nil
		}
		for i, r := range bookings {
			if r != nil {
				ids, lines = append(ids, r.ID), append(lines, bookingLine(lang, i+1, r))
			}
		}
	}
	return ids, lines
}

// fullReference turns a short reference typed by the person into the identifier of their own record. Anything else, or
// a reference two records share, is returned unchanged.
func (p *ConversationProcessor) fullReference(ctx context.Context, lang, actorID, name, value string) string {
	short := shortRefRe.FindString(strings.ToLower(value))
	if short == "" {
		return value
	}
	ids, _ := p.ownRecords(ctx, lang, actorID, name)
	match := ""
	for _, id := range ids {
		if strings.HasPrefix(strings.ToLower(id), short) {
			if match != "" {
				return value
			}
			match = id
		}
	}
	if match == "" {
		return value
	}
	return match
}

// showReferences adds to the question "which one?" the records the person can answer with.
func (p *ConversationProcessor) showReferences(ctx context.Context, resp *domain.ConversationResponse, missing []domain.MissingParameter, actor domain.CommerceActor) {
	if resp == nil || len(missing) == 0 || !actor.IsAuthenticated() {
		return
	}
	if _, lines := p.ownRecords(ctx, resp.Language, actor.ID, missing[0].Name); len(lines) > 0 {
		resp.Text += "\n" + strings.Join(lines, "\n")
	}
}

// cancelSummary says which order or booking a cancellation to confirm is about; "" for another action or a record
// that is not one of the person's latest.
func (p *ConversationProcessor) cancelSummary(ctx context.Context, lang, actorID string, action *domain.CommerceAction) string {
	name := ""
	switch action.ActionType {
	case domain.ActionCancelOrder:
		name = "order_id"
	case domain.ActionCancelReservation:
		name = "reservation_id"
	default:
		return ""
	}
	id, _ := action.Parameters[name].(string)
	ids, lines := p.ownRecords(ctx, lang, actorID, name)
	for i := range ids {
		if ids[i] == id {
			return tr(lang, "To cancel:", "À annuler :") + "\n" + lines[i]
		}
	}
	return ""
}

// StopAlertsKey is the response metadata asking the channel to send this person no more alerts; its value is their id.
const StopAlertsKey = "stop_alerts"

// serviceReply answers a message about payments, orders, bookings, refunds, data or reaching a person. handled is false
// for any other message.
func (p *ConversationProcessor) serviceReply(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	topic := serviceTopicOf(req.MessageText)
	if topic == topicNone {
		return nil, false
	}
	// A price asked is answered when one offer is in sight and can be read; "stop" concerns the chat that sends alerts.
	var asked *domain.Listing
	if topic == topicPrice {
		id := currentListingID(cx)
		if id == "" || p.listings == nil {
			return nil, false
		}
		l, err := p.listings.FindByID(ctx, id)
		if err != nil || l == nil || !l.IsPublished() || l.PriceAmount <= 0 {
			return nil, false
		}
		asked = l
	}
	if topic == topicStop && (replyChannel(ctx, conv) != domain.ChannelWhatsApp || cx.HasMissingParameters()) {
		return nil, false
	}
	// The subject changed: a question that was waiting is dropped. A payment under way is kept.
	dropWaiting := func() {
		if cx.HasMissingParameters() {
			cx.MissingParameters, cx.PendingAction = nil, nil
		}
		cx.CurrentIntent = nil
	}
	reply := func(resp *domain.ConversationResponse) (*ProcessResult, bool) {
		_ = p.saveContext(ctx, conv.ID, cx)
		return &ProcessResult{ConversationID: conv.ID, Response: resp}, true
	}
	say := func(lines ...string) (*ProcessResult, bool) {
		dropWaiting()
		var kept []string
		for _, l := range lines {
			if l != "" {
				kept = append(kept, l)
			}
		}
		resp := domain.NewConversationResponse(strings.Join(kept, "\n"), cx.Language)
		resp.Metadata["source"] = "service_reply"
		return reply(resp)
	}

	switch topic {
	case topicStop:
		dropWaiting()
		resp := domain.NewConversationResponse(tr(cx.Language, "Noted: no more negotiation alerts here. You can still write “my negotiations”. The result of a payment you start is still announced.",
			"C’est noté : plus d’alertes de négociation ici. Vous pouvez toujours écrire « mes négociations ». Le résultat d’un paiement que vous lancez vous reste annoncé."), cx.Language)
		resp.Metadata["source"] = "service_reply"
		resp.Metadata[StopAlertsKey] = req.Actor.ID
		return reply(resp)
	case topicPrice:
		return say(fmt.Sprintf("%s — %s", asked.Title, formatPrice(asked.PriceAmount, asked.PriceCurrency)),
			tr(cx.Language, "Say “buy it” to order it.", "Dites « achète-le » pour commander."))
	case topicThanks:
		return say(tr(cx.Language, "You're welcome! Tell me whenever you need something else.", "Avec plaisir ! Écrivez-moi dès que vous avez besoin d’autre chose."))
	case topicGoodbye:
		return say(tr(cx.Language, "Goodbye, and see you soon on Trezutil.", "Au revoir, et à bientôt sur Trezutil."))
	case topicNegotiate:
		site := ""
		if p.webURL != "" {
			site = p.webURL
		}
		return say(tr(cx.Language, "Negotiating isn't done by writing here. On the website, signed in with this number, open an offer and choose “Negotiate”: Trezutil asks the supplier for their best price without revealing your ceiling.",
			"La négociation ne se fait pas encore en écrivant ici. Sur le site, connecté avec ce numéro, ouvrez une offre et choisissez « Négocier » : Trezutil demande le meilleur prix au fournisseur sans révéler votre plafond."), site)
	case topicHuman:
		return say(p.contactLine(cx.Language))
	case topicData:
		manage := ""
		if p.webURL != "" {
			manage = tr(cx.Language, "You can delete your conversations and business memory yourself here: ", "Vous pouvez supprimer vous-même vos conversations et votre mémoire commerciale ici : ") + p.webURL + "/settings"
		}
		return say(tr(cx.Language, "Nothing was deleted. Deleting a whole account is done on written request.", "Rien n’a été supprimé. La suppression complète d’un compte se fait sur demande écrite."), manage, p.contactLine(cx.Language))
	}

	if !req.Actor.IsAuthenticated() {
		return say(tr(cx.Language, "Sign in with your phone number to see your orders and bookings.", "Connectez-vous avec votre numéro de téléphone pour voir vos commandes et réservations."))
	}

	if topic == topicReservations {
		if p.reservations == nil {
			return nil, false
		}
		bookings, err := p.reservations.FindByCustomerID(ctx, req.Actor.ID, shownOrders, 0)
		if err != nil {
			p.logger.Error().Err(err).Str("conversation_id", conv.ID).Msg("Failed to read the customer's bookings")
			return say(tr(cx.Language, "I can't read your bookings right now. Nothing was changed; please try again in a moment.", "Je n’arrive pas à lire vos réservations pour le moment. Rien n’a été modifié ; réessayez dans un instant."))
		}
		if len(bookings) == 0 {
			return say(tr(cx.Language, "You have no booking yet on this account.", "Vous n’avez pas encore de réservation sur ce compte."))
		}
		lines := []string{tr(cx.Language, "Your bookings:", "Vos réservations :")}
		for i, r := range bookings {
			if r != nil {
				lines = append(lines, bookingLine(cx.Language, i+1, r))
			}
		}
		if p.webURL != "" {
			lines = append(lines, tr(cx.Language, "Details:", "Détails :"), p.webURL+"/purchases")
		}
		return say(lines...)
	}

	orders, listed := p.recentOrders(ctx, conv, cx, req.Actor.ID)
	switch topic {
	case topicRefund:
		return say(tr(cx.Language, "A refund can't be made from this conversation, and nothing was changed. Ask the supplier of the order concerned.",
			"Un remboursement ne peut pas être fait depuis cette conversation, et rien n’a été modifié. Adressez-vous au fournisseur de la commande concernée."),
			p.contactLine(cx.Language), listed)
	case topicOrderProblem:
		return say(tr(cx.Language, "I'm sorry about that. Contact the supplier from your order first.", "Désolé pour ce problème. Contactez d’abord le fournisseur depuis votre commande."),
			p.contactLine(cx.Language), listed)
	case topicPaymentClaim:
		return say(tr(cx.Language, "A payment counts only once your operator or bank confirms it to us, so a message can't confirm it. If you were debited and the order below is not marked paid, don't pay again.",
			"Un paiement n’est pris en compte qu’une fois confirmé par votre opérateur ou votre banque : un message ne suffit pas. Si vous avez été débité et que la commande ci-dessous n’est pas indiquée payée, ne payez pas une deuxième fois."),
			listed, p.contactLine(cx.Language))
	}

	// topicPayOrder: the latest order still to be paid.
	for _, order := range orders {
		if order == nil || (order.Status != domain.OrderStatusDraft && order.Status != domain.OrderStatusPendingPayment) {
			continue
		}
		dropWaiting()
		resp := domain.NewConversationResponse(tr(cx.Language, "Order to pay:", "Commande à payer :")+"\n"+orderLine(cx.Language, 1, order), cx.Language)
		resp.Metadata["source"] = "service_reply"
		underWay := cx.Checkout != nil && cx.Checkout.Step == stepWaiting
		if underWay || !p.proposePayment(ctx, conv, cx, resp, order.ID, order.OrganizationID, order.TotalAmount) {
			if link := p.payLink(order.ID); link != "" {
				resp.Text += "\n" + tr(cx.Language, "Pay it here:", "Payez-la ici :") + "\n" + link
			}
		}
		return reply(resp)
	}
	if len(orders) > 0 {
		return say(tr(cx.Language, "You have no order waiting for payment.", "Vous n’avez aucune commande en attente de paiement."), listed)
	}
	return say(listed)
}
