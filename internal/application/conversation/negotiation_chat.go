package conversation

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/negotiation"
	"github.com/trezutil/trezutil/internal/domain"
)

// Negotiating on WhatsApp. The engine is the website's (application/negotiation): its rules, its mandate and its
// journal. The chat asks what the engine needs (which offer, how many, the price wished for, the ceiling), shows the
// answers and carries the buyer's decisions. Nothing is sent, accepted, refused or cancelled without a yes to a
// sentence saying what will happen. No model is involved: every figure is the buyer's or the supplier's.

// Negotiator is the negotiation engine as a buyer uses it.
type Negotiator interface {
	Start(ctx context.Context, buyerID string, req negotiation.StartRequest) (*negotiation.Snapshot, error)
	ListForBuyer(ctx context.Context, buyerID string) ([]negotiation.Snapshot, error)
	Get(ctx context.Context, buyerID, id string) (*negotiation.Snapshot, error)
	Accept(ctx context.Context, buyerID, id, offerID string) (*negotiation.Snapshot, error)
	Reject(ctx context.Context, buyerID, id, participantID string) (*negotiation.Snapshot, error)
	Counter(ctx context.Context, buyerID, id string, req negotiation.CounterRequest) (*negotiation.Snapshot, error)
	Cancel(ctx context.Context, buyerID, id string) (*negotiation.Snapshot, error)
}

// ListingReader reads a published offer.
type ListingReader interface {
	FindByID(ctx context.Context, id string) (*domain.Listing, error)
}

// WithNegotiations lets a price be negotiated from WhatsApp.
func (p *ConversationProcessor) WithNegotiations(negotiator Negotiator, listings ListingReader) *ConversationProcessor {
	p.negotiator, p.listings = negotiator, listings
	return p
}

// NegotiationWatchKey is the response metadata asking the channel to report the answers of a negotiation just started.
const NegotiationWatchKey = "negotiation_watch"

// NegotiationWatch names a negotiation to report on.
type NegotiationWatch struct {
	NegotiationID, UserID, Language string
}

// The steps of a negotiation in a chat.
const (
	hagOffers        = "offers"   // which offer?
	hagQuantity      = "quantity" // how many?
	hagTarget        = "target"   // the unit price wished for
	hagCeiling       = "ceiling"  // the most accepted
	hagConfirm       = "confirm"  // send the request?
	hagBoard         = "board"    // the offers were listed
	hagConfirmAccept = "confirm_accept"
	hagConfirmReject = "confirm_reject"
	hagConfirmCount  = "confirm_counter"
	hagConfirmCancel = "confirm_cancel"
)

const (
	negotiationQuestionLife = 30 * time.Minute
	maxNegotiatedOffers     = 5
	negotiationsShown       = 3 // closed requests recalled under the open ones
	negotiateButtonFR       = "Négocier le prix"
	negotiateButtonEN       = "Negotiate the price"
)

var (
	myNegotiationsRe = regexp.MustCompile(`(?i)\b(?:mes|ma|my)\s+(?:derni[èe]res?\s+)?(?:n[ée]gociations?|negotiations?)\b|^\s*(?:les\s+)?(?:n[ée]gociations|negotiations)\s*[?.!]*$`)
	acceptOfferRe    = regexp.MustCompile(`(?i)^\s*(?:j')?(?:accepte[rz]?|accept)(?:\s+(?:l'|la\s+|the\s+)?(?:offre|offer)?\s*(?:n[°º]\s*)?(\d{1,2}))?\s*[.!]*$`)
	rejectOfferRe    = regexp.MustCompile(`(?i)^\s*(?:je\s+)?(?:refuse[rz]?|reject|decline)(?:\s+(?:l'|la\s+|the\s+)?(?:offre|offer)?\s*(?:n[°º]\s*)?(\d{1,2}))?\s*[.!]*$`)
	counterOfferRe   = regexp.MustCompile(`(?i)^\s*(?:je\s+)?(?:propose[rz]?|contre[- ]?propos(?:e|er|ition)|counter(?:[- ]?offer)?)\s+(?:[àa]\s+)?(\d[\d .,]*?(?:\s*(?:usd|us\$|\$|cdf|fc|dollars?|francs?))?)(?:\s+(?:pour|sur|for|to)\s+(?:l'|la\s+|the\s+)?(?:offre|offer)?\s*(?:n[°º]\s*)?(\d{1,2}))?\s*[.!]*$`)
	cancelRequestRe  = regexp.MustCompile(`(?i)^\s*(?:je\s+(?:veux\s+)?)?(?:annule[rz]?|cancel)\s+(?:la|ma|cette|the|my)?\s*(?:n[ée]gociation|negotiation)(?:\s+(\d{1,2}))?\s*[.!]*$`)
	allOffersRe      = regexp.MustCompile(`(?i)^\s*(?:toutes?(?:\s+les\s+offres)?|les\s+toutes|all(?:\s+of\s+them)?|tout)\s*[.!]*$`)
	samePriceRe      = regexp.MustCompile(`(?i)\b(?:m[êe]me|pareil|identique|same)\b`)
	abandonRe        = regexp.MustCompile(`(?i)^\s*(?:non|no|annuler?|cancel|stop|abandonner?|laisse[rz]? tomber|plus tard|later)\s*[.!]*$`)
	priceNumberRe    = regexp.MustCompile(`\d{1,3}(?:[ \x{00a0}\x{202f}.]\d{3})+(?:[.,]\d{1,2})?|\d+(?:[.,]\d{1,2})?`)
	offeredPriceRe   = regexp.MustCompile(`(?i)(?:^|\s)(?:[àa]|pour|at|for)\s+(\d[\d .,]*)\s*(?:usd|us\$|\$|cdf|fc|dollars?|francs?)?\s*[.!?]*$`)
	francWordRe      = regexp.MustCompile(`(?i)(?:\b(?:cdf|fc|francs?)\b)`)
	dollarWordRe     = regexp.MustCompile(`(?i)(?:\b(?:usd|dollars?)\b|\$)`)
)

// readPrice reads one price from a short answer, in the currency of the offer: "30", "30,5 $", "42 000 FC". wrong says
// the answer named another currency; ok is false for anything that is not one price.
func readPrice(text, currency string) (minor int64, wrong, ok bool) {
	if len(strings.Fields(text)) > 7 || searchVerbRe.MatchString(text) || buyVerbRe.MatchString(text) {
		return 0, false, false
	}
	found := priceNumberRe.FindAllString(text, -1)
	if len(found) != 1 {
		return 0, false, false
	}
	number := strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(found[0])
	// "42.000" groups thousands; "30.5" and "30,50" have cents.
	if i := strings.LastIndexAny(number, ".,"); i >= 0 && len(number)-i-1 == 3 {
		number = strings.NewReplacer(".", "", ",", "").Replace(number)
	} else {
		number = strings.ReplaceAll(number, ",", ".")
	}
	value, err := strconv.ParseFloat(number, 64)
	if err != nil || value <= 0 || value > 1e9 {
		return 0, false, false
	}
	currency = strings.ToUpper(currency)
	if (currency == "USD" && francWordRe.MatchString(text)) || (currency == "CDF" && dollarWordRe.MatchString(text)) {
		return 0, true, true
	}
	return int64(math.Round(value * 100)), false, true
}

// negotiationReply words one step; choices are offered as buttons or a list.
func (p *ConversationProcessor) negotiationReply(cx *domain.ConversationContext, text string, choices ...string) *domain.ConversationResponse {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "negotiation"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return resp
}

// awaitYes asks for the yes that sends, accepts, refuses or cancels.
func (p *ConversationProcessor) awaitYes(cx *domain.ConversationContext, step, text string) *domain.ConversationResponse {
	cx.Haggle.Step, cx.Haggle.Token = step, "neg-"+domain.NewID()
	resp := p.negotiationReply(cx, text)
	resp.SetConfirmation(domain.ConversationConfirmation{ActionID: cx.Haggle.Token, Summary: "negotiation"})
	return resp
}

// startsNegotiation reports whether a message asks to negotiate or to see negotiations.
func startsNegotiation(text string) bool {
	text = strings.ReplaceAll(text, "’", "'")
	return myNegotiationsRe.MatchString(text) || cancelRequestRe.MatchString(text) || (negotiateRe.MatchString(text) && !searchVerbRe.MatchString(text))
}

// negotiationChat answers what concerns a negotiation. handled is false for any other message.
func (p *ConversationProcessor) negotiationChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.negotiator == nil || p.listings == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(strings.ReplaceAll(req.MessageText, "’", "'"))
	if h := cx.Haggle; h != nil && time.Since(time.Unix(h.UpdatedAt, 0)) > negotiationQuestionLife {
		cx.Haggle = nil
		_ = p.saveContext(ctx, conv.ID, cx)
	}
	answer := func(resp *domain.ConversationResponse) (*ProcessResult, bool) {
		// The negotiation takes over: nothing else waits for an answer, and only "pay" resumes a payment not started.
		dropQuestionsKeepingNegotiation(cx)
		cx.CurrentIntent = nil
		if cx.Checkout != nil && cx.Checkout.Step != stepWaiting {
			cx.Checkout.Step = stepLater
		}
		if cx.Haggle != nil {
			cx.Haggle.UpdatedAt = time.Now().Unix()
		}
		_ = p.saveContext(ctx, conv.ID, cx)
		return p.negotiationResult(conv, resp), true
	}
	if cx.Haggle != nil && cx.Haggle.Step != hagBoard {
		if resp := p.negotiationStep(ctx, conv, cx, req, text); resp != nil {
			// An accepted offer may offer its payment: that checkout is the new one, left as it is.
			if cx.Haggle == nil && resp.Metadata[CheckoutKey] != nil {
				_ = p.saveContext(ctx, conv.ID, cx)
				return p.negotiationResult(conv, resp), true
			}
			return answer(resp)
		}
		cx.Haggle = nil // about something else: the question is dropped, nothing was sent
		_ = p.saveContext(ctx, conv.ID, cx)
	}

	if m := cancelRequestRe.FindStringSubmatch(text); m != nil {
		return answer(p.askCancel(ctx, cx, req.Actor.ID, m[1]))
	}
	if myNegotiationsRe.MatchString(text) {
		return answer(p.negotiationBoard(ctx, cx, req.Actor.ID))
	}
	for _, command := range []struct {
		pattern *regexp.Regexp
		step    string
	}{{acceptOfferRe, hagConfirmAccept}, {rejectOfferRe, hagConfirmReject}, {counterOfferRe, hagConfirmCount}} {
		m := command.pattern.FindStringSubmatch(text)
		if m == nil {
			continue
		}
		number, price := m[len(m)-1], ""
		if command.step == hagConfirmCount {
			price = m[1]
		}
		// "j'accepte" alone only answers a list of offers just shown.
		if number == "" && (cx.Haggle == nil || cx.Haggle.Step != hagBoard) {
			continue
		}
		if resp := p.askDecision(ctx, cx, req.Actor.ID, command.step, number, price); resp != nil {
			return answer(resp)
		}
	}
	if negotiateRe.MatchString(text) && !searchVerbRe.MatchString(text) {
		return answer(p.startNegotiation(ctx, cx, req.Actor.ID, text))
	}
	return nil, false
}

func (p *ConversationProcessor) negotiationResult(conv *domain.Conversation, resp *domain.ConversationResponse) *ProcessResult {
	return &ProcessResult{ConversationID: conv.ID, Response: resp, RequiresUserInput: true}
}

func dropQuestionsKeepingNegotiation(cx *domain.ConversationContext) {
	h := cx.Haggle
	dropQuestions(cx)
	cx.Haggle = h
}

// ---------------------------------------------------------------- starting a request

// startNegotiation finds which offer is meant, then asks what is missing.
func (p *ConversationProcessor) startNegotiation(ctx context.Context, cx *domain.ConversationContext, userID, text string) *domain.ConversationResponse {
	cx.Haggle = &domain.ChatNegotiation{Step: hagOffers}
	// A price said with the request ("négocier à 30 dollars") is the one wished for.
	said := ""
	if m := offeredPriceRe.FindStringSubmatch(text); m != nil {
		said = strings.TrimSpace(m[0])
		text = strings.TrimSpace(strings.TrimSuffix(text, m[0]))
	}
	cx.Haggle.Said = said
	var ids []string
	switch id := referencedResultID(text, cx); {
	case id != "":
		ids = []string{id}
	case currentListingID(cx) != "":
		ids = []string{currentListingID(cx)}
	case len(cx.ResultItems) > 1:
		return p.negotiationReply(cx, tr(cx.Language, "Which offer do you want to negotiate? Reply with its number, or “all” to ask each of them.",
			"Quelle offre voulez-vous négocier ? Répondez avec son numéro, ou « toutes » pour les interroger toutes."), p.offerNumbers(cx)...)
	}
	if len(ids) == 0 {
		cx.Haggle = nil
		return p.negotiationIntro(ctx, cx, userID)
	}
	return p.chooseOffers(ctx, cx, ids)
}

func (p *ConversationProcessor) offerNumbers(cx *domain.ConversationContext) []string {
	var out []string
	for i := range cx.ResultItems {
		if i == maxNegotiatedOffers {
			break
		}
		out = append(out, strconv.Itoa(i+1))
	}
	return append(out, tr(cx.Language, "All", "Toutes"))
}

func highestPrice(h *domain.ChatNegotiation) int64 {
	var high int64
	for _, l := range h.Listings {
		if l.UnitMinor > high {
			high = l.UnitMinor
		}
	}
	return high
}

// chooseOffers keeps the offers that can be negotiated and asks how many are wanted.
func (p *ConversationProcessor) chooseOffers(ctx context.Context, cx *domain.ConversationContext, ids []string) *domain.ConversationResponse {
	var chosen []domain.ChatNegotiationListing
	demo, other := false, false
	for _, id := range ids {
		if len(chosen) == maxNegotiatedOffers {
			break
		}
		l, err := p.listings.FindByID(ctx, id)
		if err != nil || l == nil || !l.IsPublished() || l.PriceAmount <= 0 {
			continue
		}
		if isDemo, _ := l.Metadata["demo"].(bool); isDemo {
			demo = true
			continue
		}
		if len(chosen) > 0 && l.PriceCurrency != chosen[0].Currency {
			other = true
			continue
		}
		chosen = append(chosen, domain.ChatNegotiationListing{ID: l.ID, Title: l.Title, UnitMinor: int64(math.Round(l.PriceAmount * 100)), Currency: l.PriceCurrency})
	}
	if len(chosen) == 0 {
		cx.Haggle = nil
		if demo {
			return p.negotiationReply(cx, tr(cx.Language, "This is a demonstration offer: its supplier doesn't negotiate. Nothing was sent.",
				"C’est une offre de démonstration : son fournisseur ne négocie pas. Rien n’a été envoyé."))
		}
		return p.negotiationReply(cx, tr(cx.Language, "This offer can't be negotiated right now. Nothing was sent.", "Cette offre ne peut pas être négociée pour le moment. Rien n’a été envoyé."))
	}
	cx.Haggle.Listings, cx.Haggle.Step = chosen, hagQuantity
	if said := cx.Haggle.Said; said != "" {
		if price, wrong, ok := readPrice(said, chosen[0].Currency); ok && !wrong && price <= highestPrice(cx.Haggle) {
			cx.Haggle.TargetMinor = price
		}
	}
	var lines []string
	for _, l := range chosen {
		lines = append(lines, fmt.Sprintf("« %s » — %s", l.Title, negotiation.Money(l.UnitMinor, l.Currency)))
	}
	if demo || other {
		lines = append(lines, tr(cx.Language, "Offers that can't be negotiated together were left out.", "Les offres qui ne peuvent pas être négociées ensemble ont été écartées."))
	}
	return p.negotiationReply(cx, tr(cx.Language, "Negotiating:", "Négociation :")+"\n"+strings.Join(lines, "\n")+"\n"+
		tr(cx.Language, "How many units do you want?", "Combien d’unités voulez-vous ?"), "1", "2", "5")
}

func (p *ConversationProcessor) askTarget(cx *domain.ConversationContext) *domain.ConversationResponse {
	cx.Haggle.Step = hagTarget
	l := cx.Haggle.Listings[0]
	return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "What unit price do you wish to pay? (listed: %s, in %s)", "Quel prix par unité souhaitez-vous payer ? (prix affiché : %s, en %s)"),
		negotiation.Money(highestPrice(cx.Haggle), l.Currency), l.Currency))
}

func (p *ConversationProcessor) askCeiling(cx *domain.ConversationContext) *domain.ConversationResponse {
	cx.Haggle.Step = hagCeiling
	l := cx.Haggle.Listings[0]
	return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "And the most you would accept per unit? The supplier never sees it. (at least %s)", "Et le maximum que vous accepteriez par unité ? Le fournisseur ne le voit jamais. (au moins %s)"),
		negotiation.Money(cx.Haggle.TargetMinor, l.Currency)), tr(cx.Language, "Same price", "Même prix"))
}

func (p *ConversationProcessor) askToSend(cx *domain.ConversationContext) *domain.ConversationResponse {
	h := cx.Haggle
	var lines []string
	for _, l := range h.Listings {
		lines = append(lines, fmt.Sprintf("%d × « %s » (%s %s)", h.Quantity, l.Title, tr(cx.Language, "listed", "affiché"), negotiation.Money(l.UnitMinor, l.Currency)))
	}
	currency := h.Listings[0].Currency
	return p.awaitYes(cx, hagConfirm, fmt.Sprintf(tr(cx.Language,
		"Ask for the best price?\n%s\nWished price: %s per unit\nMaximum: %s (never told to the supplier)\nAnswers are expected within 48 hours. Trezutil may counter up to 2 times between these two prices. Nothing is ordered without your approval.",
		"Demander le meilleur prix ?\n%s\nPrix souhaité : %s l’unité\nMaximum : %s (jamais communiqué au fournisseur)\nRéponse attendue sous 48 h. Trezutil peut faire jusqu’à 2 contre-propositions entre ces deux prix. Rien n’est commandé sans votre accord."),
		strings.Join(lines, "\n"), negotiation.Money(h.TargetMinor, currency), negotiation.Money(h.MaxMinor, currency)))
}

// negotiationStep reads the answer to the question waiting, or returns nil when the message is about something else.
func (p *ConversationProcessor) negotiationStep(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest, text string) *domain.ConversationResponse {
	h := cx.Haggle
	words := len(strings.Fields(text))
	confirming := h.Token != "" && strings.HasPrefix(h.Step, hagConfirm)
	if abandonRe.MatchString(text) || (confirming && isNegative(text) && words <= 3) {
		cx.Haggle = nil
		return p.negotiationReply(cx, tr(cx.Language, "No problem — nothing was sent or changed.", "Pas de souci — rien n’a été envoyé ni modifié."))
	}
	other := words > 7 || isNewRequest(text) || (words > 2 && resultNumberRef.MatchString(text)) || myNegotiationsRe.MatchString(text) || serviceTopicOf(text) != topicNone && serviceTopicOf(text) != topicNegotiate

	if confirming {
		if isAffirmative(text) && words <= 4 {
			return p.carryOut(ctx, conv, cx, req.Actor.ID)
		}
		if other || words > 3 {
			return nil
		}
		resp := p.negotiationReply(cx, tr(cx.Language, "Just a quick yes or no, please — shall I go ahead?", "Juste un oui ou un non, s’il vous plaît — je continue ?"))
		resp.SetConfirmation(domain.ConversationConfirmation{ActionID: h.Token, Summary: "negotiation"})
		return resp
	}

	switch h.Step {
	case hagOffers:
		if allOffersRe.MatchString(text) {
			var ids []string
			for _, item := range cx.ResultItems {
				ids = append(ids, item.ID)
			}
			return p.chooseOffers(ctx, cx, ids)
		}
		if id := referencedResultID(text, cx); id != "" && words <= 6 {
			return p.chooseOffers(ctx, cx, []string{id})
		}
		if other {
			return nil
		}
		return p.negotiationReply(cx, tr(cx.Language, "Reply with the number of the offer, or “all”.", "Répondez avec le numéro de l’offre, ou « toutes »."), p.offerNumbers(cx)...)
	case hagQuantity:
		if n, ok := countAnswer("quantity", text); ok && n <= 100000 {
			h.Quantity = n
			if h.TargetMinor > 0 {
				return p.askCeiling(cx)
			}
			return p.askTarget(cx)
		}
		if other {
			return nil
		}
		return p.negotiationReply(cx, tr(cx.Language, "How many units? Reply with a number.", "Combien d’unités ? Répondez avec un nombre."), "1", "2", "5")
	case hagTarget, hagCeiling:
		currency := h.Listings[0].Currency
		if h.Step == hagCeiling && samePriceRe.MatchString(text) && words <= 4 {
			h.MaxMinor = h.TargetMinor
			return p.askToSend(cx)
		}
		price, wrong, ok := readPrice(text, currency)
		switch {
		case !ok && other:
			return nil
		case !ok:
			return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "I need one price in %s, for example 30.", "Il me faut un prix en %s, par exemple 30."), currency))
		case wrong:
			return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "This offer is priced in %s. What price in %s?", "Cette offre est en %s. Quel prix en %s ?"), currency, currency))
		case h.Step == hagTarget && price > highestPrice(h):
			return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "That is above the listed price (%s). What price do you wish to pay?", "C’est au-dessus du prix affiché (%s). Quel prix souhaitez-vous payer ?"), negotiation.Money(highestPrice(h), currency)))
		case h.Step == hagTarget:
			h.TargetMinor = price
			return p.askCeiling(cx)
		case price < h.TargetMinor:
			return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "The maximum can't be under your wished price (%s).", "Le maximum ne peut pas être inférieur au prix souhaité (%s)."), negotiation.Money(h.TargetMinor, currency)),
				tr(cx.Language, "Same price", "Même prix"))
		}
		h.MaxMinor = price
		return p.askToSend(cx)
	}
	return nil
}

// ---------------------------------------------------------------- deciding

// carryOut does what was just confirmed.
func (p *ConversationProcessor) carryOut(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	h := cx.Haggle
	step := h.Step
	h.Token = ""
	cx.Haggle = nil
	var chosen domain.ChatNegotiationOffer
	if h.Chosen != nil {
		chosen = *h.Chosen
	}
	switch step {
	case hagConfirm:
		var ids []string
		for _, l := range h.Listings {
			ids = append(ids, l.ID)
		}
		snap, err := p.negotiator.Start(ctx, userID, negotiation.StartRequest{ListingIDs: ids, Quantity: h.Quantity,
			TargetPrice: float64(h.TargetMinor) / 100, MaxPrice: float64(h.MaxMinor) / 100, ConversationID: conv.ID})
		if err != nil {
			return p.negotiationFailure(cx, err)
		}
		n := snap.Negotiation
		resp := p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language,
			"Sent ✅ Asked %d supplier(s) for %d × « %s ». They answer in their Trezutil space before %s. I'll write here when an answer arrives, as long as WhatsApp allows it (24 hours after your last message). Write “my negotiations” at any time.",
			"C’est envoyé ✅ %d fournisseur(s) interrogé(s) pour %d × « %s ». La réponse se fait dans l’espace fournisseur Trezutil avant le %s. Je vous écris ici quand une réponse arrive, tant que WhatsApp le permet (24 h après votre dernier message). Écrivez « mes négociations » à tout moment."),
			len(snap.Participants), n.Quantity, n.Title, n.Deadline.In(platformZone).Format("02/01 à 15:04")), tr(cx.Language, "My negotiations", "Mes négociations"))
		resp.Metadata[NegotiationWatchKey] = NegotiationWatch{NegotiationID: n.ID, UserID: userID, Language: cx.Language}
		return resp
	case hagConfirmAccept:
		snap, err := p.negotiator.Accept(ctx, userID, chosen.NegotiationID, chosen.OfferID)
		if err != nil {
			return p.negotiationFailure(cx, err)
		}
		offer, supplier := findOffer(snap, chosen)
		resp := p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "Offer accepted ✅ Your order with %s is created.", "Offre acceptée ✅ Votre commande auprès de %s est créée."), supplierName(cx.Language, supplier)))
		if offer != nil && supplier != nil && snap.Negotiation.OrderID != "" {
			total := domain.NewMoney(offer.UnitMinor*int64(offer.Quantity), snap.Negotiation.Currency)
			if !p.proposePayment(ctx, conv, cx, resp, snap.Negotiation.OrderID, supplier.OrganizationID, total) {
				if link := p.payLink(snap.Negotiation.OrderID); link != "" {
					resp.Text += "\n" + tr(cx.Language, "Pay it here:", "Payez-la ici :") + "\n" + link
				}
			}
		}
		return resp
	case hagConfirmReject:
		if _, err := p.negotiator.Reject(ctx, userID, chosen.NegotiationID, chosen.ParticipantID); err != nil {
			return p.negotiationFailure(cx, err)
		}
		return p.negotiationReply(cx, tr(cx.Language, "Offer refused. The supplier is told.", "Offre refusée. Le fournisseur en est informé."), tr(cx.Language, "My negotiations", "Mes négociations"))
	case hagConfirmCount:
		if _, err := p.negotiator.Counter(ctx, userID, chosen.NegotiationID, negotiation.CounterRequest{ParticipantID: chosen.ParticipantID, UnitPrice: float64(h.CounterMinor) / 100}); err != nil {
			return p.negotiationFailure(cx, err)
		}
		return p.negotiationReply(cx, tr(cx.Language, "Counter-offer sent ✅ I'll write here when the supplier answers, within WhatsApp's 24 hours.", "Contre-proposition envoyée ✅ Je vous écris ici à la réponse du fournisseur, dans les 24 h permises par WhatsApp."),
			tr(cx.Language, "My negotiations", "Mes négociations"))
	case hagConfirmCancel:
		if _, err := p.negotiator.Cancel(ctx, userID, chosen.NegotiationID); err != nil {
			return p.negotiationFailure(cx, err)
		}
		return p.negotiationReply(cx, tr(cx.Language, "Request cancelled. The suppliers are told.", "Demande annulée. Les fournisseurs en sont informés."))
	}
	return p.negotiationReply(cx, tr(cx.Language, "Nothing was changed.", "Rien n’a été modifié."))
}

func (p *ConversationProcessor) negotiationFailure(cx *domain.ConversationContext, err error) *domain.ConversationResponse {
	var invalidField *negotiation.InvalidError
	var guard *negotiation.GuardError
	say := func(en, fr string) *domain.ConversationResponse {
		return p.negotiationReply(cx, tr(cx.Language, en, fr))
	}
	switch {
	case errors.Is(err, negotiation.ErrDemoSupplier):
		return say("Demonstration suppliers don't negotiate. Nothing was sent.", "Les fournisseurs de démonstration ne négocient pas. Rien n’a été envoyé.")
	case errors.Is(err, negotiation.ErrOwnOffer):
		return say("You can't negotiate with your own business. Nothing was sent.", "Vous ne pouvez pas négocier avec votre propre entreprise. Rien n’a été envoyé.")
	case errors.Is(err, negotiation.ErrUnavailable), errors.Is(err, domain.ErrListingUnavailable):
		return say("This offer is no longer published. Nothing was changed.", "Cette offre n’est plus publiée. Rien n’a été modifié.")
	case errors.Is(err, negotiation.ErrClosed):
		return say("This negotiation is closed. Nothing was changed.", "Cette négociation est close. Rien n’a été modifié.")
	case errors.Is(err, negotiation.ErrOfferExpired):
		return say("This offer is no longer valid. Nothing was changed.", "Cette offre n’est plus valable. Rien n’a été modifié.")
	case errors.Is(err, negotiation.ErrConflict):
		return say("The negotiation changed meanwhile. Nothing was done; write “my negotiations” to see it.", "La négociation a changé entre-temps. Rien n’a été fait ; écrivez « mes négociations » pour la revoir.")
	case errors.As(err, &invalidField), errors.As(err, &guard):
		return say("That isn't possible on this negotiation anymore. Nothing was changed.", "Cette action n’est plus possible sur cette négociation. Rien n’a été modifié.")
	}
	p.logger.Error().Err(err).Msg("Negotiation from the chat failed")
	return say("I couldn't complete that. Check “my negotiations” before trying again.", "Je n’ai pas pu terminer. Vérifiez « mes négociations » avant de réessayer.")
}

func findOffer(snap *negotiation.Snapshot, chosen domain.ChatNegotiationOffer) (*negotiation.Offer, *negotiation.Participant) {
	if snap == nil {
		return nil, nil
	}
	for i := range snap.Offers {
		if snap.Offers[i].ID == chosen.OfferID {
			return &snap.Offers[i], snap.Participant(snap.Offers[i].ParticipantID)
		}
	}
	return nil, snap.Participant(chosen.ParticipantID)
}

func supplierName(lang string, p *negotiation.Participant) string {
	if p == nil || p.SupplierName == "" {
		return tr(lang, "the supplier", "ce fournisseur")
	}
	return p.SupplierName
}

// askDecision names the offer and asks to confirm accepting, refusing or countering it. It returns nil when there is no
// offer to decide on, so that the message is read as something else.
func (p *ConversationProcessor) askDecision(ctx context.Context, cx *domain.ConversationContext, userID, step, number, price string) *domain.ConversationResponse {
	var offers []domain.ChatNegotiationOffer
	if cx.Haggle != nil && cx.Haggle.Step == hagBoard {
		offers = cx.Haggle.Offers
	} else {
		list, err := p.negotiator.ListForBuyer(ctx, userID)
		if err != nil {
			return p.negotiationFailure(cx, err)
		}
		_, offers, _ = boardLines(cx.Language, list)
	}
	if len(offers) == 0 {
		return nil
	}
	index := 0
	if number != "" {
		n, _ := strconv.Atoi(number)
		index = n - 1
	} else if len(offers) > 1 {
		return p.negotiationReply(cx, tr(cx.Language, "Which offer? Add its number, for example “accept 1”.", "Quelle offre ? Ajoutez son numéro, par exemple « accepter 1 »."))
	}
	if index < 0 || index >= len(offers) {
		return p.negotiationReply(cx, tr(cx.Language, "There's no offer with that number. Write “my negotiations” to see them.", "Aucune offre ne porte ce numéro. Écrivez « mes négociations » pour les voir."))
	}
	chosen := offers[index]
	snap, err := p.negotiator.Get(ctx, userID, chosen.NegotiationID)
	if err != nil {
		return p.negotiationFailure(cx, err)
	}
	offer, supplier := findOffer(snap, chosen)
	if offer == nil || offer.Status != negotiation.OfferOpen || !snap.Negotiation.Status.Open() {
		cx.Haggle = nil
		return p.negotiationReply(cx, tr(cx.Language, "That offer is no longer open. Write “my negotiations” to see what's current.", "Cette offre n’est plus ouverte. Écrivez « mes négociations » pour voir la situation."))
	}
	n := snap.Negotiation
	title := n.Title
	if supplier != nil {
		title = supplier.ListingTitle
	}
	cx.Haggle = &domain.ChatNegotiation{Step: hagBoard, Offers: offers, Chosen: &chosen}
	switch step {
	case hagConfirmAccept:
		return p.awaitYes(cx, step, fmt.Sprintf(tr(cx.Language, "Accept %s's offer?\n%d × « %s » at %s per unit, %s in total.\nAn order is created; nothing is debited without your approval.",
			"Accepter l’offre de %s ?\n%d × « %s » à %s l’unité, soit %s au total.\nUne commande sera créée ; rien n’est débité sans votre accord."),
			supplierName(cx.Language, supplier), offer.Quantity, title, negotiation.Money(offer.UnitMinor, n.Currency), negotiation.Money(offer.UnitMinor*int64(offer.Quantity), n.Currency)))
	case hagConfirmReject:
		return p.awaitYes(cx, step, fmt.Sprintf(tr(cx.Language, "Refuse %s's offer at %s per unit?", "Refuser l’offre de %s à %s l’unité ?"),
			supplierName(cx.Language, supplier), negotiation.Money(offer.UnitMinor, n.Currency)))
	}
	counter, wrong, ok := readPrice(price, n.Currency)
	switch {
	case !ok || wrong:
		return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "I need one price in %s, for example “offer 30 for 1”.", "Il me faut un prix en %s, par exemple « proposer 30 pour 1 »."), n.Currency))
	case counter >= offer.UnitMinor:
		return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "Your price must be under their offer (%s). To take it, write “accept %d”.", "Votre prix doit être inférieur à son offre (%s). Pour la prendre, écrivez « accepter %d »."), negotiation.Money(offer.UnitMinor, n.Currency), index+1))
	case supplier != nil && supplier.Round > snap.Mandate.MaxRounds:
		return p.negotiationReply(cx, tr(cx.Language, "No round of counter-offers is left with this supplier. You can accept or refuse.", "Plus aucune contre-proposition n’est possible avec ce fournisseur. Vous pouvez accepter ou refuser."))
	}
	cx.Haggle.CounterMinor = counter
	return p.awaitYes(cx, step, fmt.Sprintf(tr(cx.Language, "Propose %s per unit to %s (their offer: %s)?", "Proposer %s l’unité à %s (son offre : %s) ?"),
		negotiation.Money(counter, n.Currency), supplierName(cx.Language, supplier), negotiation.Money(offer.UnitMinor, n.Currency)))
}

// askCancel names the open request and asks to confirm cancelling it.
func (p *ConversationProcessor) askCancel(ctx context.Context, cx *domain.ConversationContext, userID, number string) *domain.ConversationResponse {
	list, err := p.negotiator.ListForBuyer(ctx, userID)
	if err != nil {
		return p.negotiationFailure(cx, err)
	}
	_, _, requests := boardLines(cx.Language, list)
	if cx.Haggle != nil && cx.Haggle.Step == hagBoard && len(cx.Haggle.Requests) > 0 {
		requests = cx.Haggle.Requests
	}
	if len(requests) == 0 {
		cx.Haggle = nil
		return p.negotiationReply(cx, tr(cx.Language, "You have no open negotiation.", "Vous n’avez aucune négociation en cours."))
	}
	index := 0
	if number != "" {
		n, _ := strconv.Atoi(number)
		index = n - 1
	} else if len(requests) > 1 {
		return p.negotiationBoard(ctx, cx, userID)
	}
	if index < 0 || index >= len(requests) {
		return p.negotiationReply(cx, tr(cx.Language, "There's no request with that number.", "Aucune demande ne porte ce numéro."))
	}
	snap, err := p.negotiator.Get(ctx, userID, requests[index])
	if err != nil {
		return p.negotiationFailure(cx, err)
	}
	cx.Haggle = &domain.ChatNegotiation{Step: hagBoard, Chosen: &domain.ChatNegotiationOffer{NegotiationID: requests[index]}}
	return p.awaitYes(cx, hagConfirmCancel, fmt.Sprintf(tr(cx.Language, "Cancel the request for %d × « %s »? The suppliers are told.", "Annuler la demande pour %d × « %s » ? Les fournisseurs en seront informés."),
		snap.Negotiation.Quantity, snap.Negotiation.Title))
}

// ---------------------------------------------------------------- following

var negotiationStatusWords = map[negotiation.Status][2]string{
	negotiation.StatusSoliciting:       {"sent, waiting for answers", "envoyée, en attente de réponse"},
	negotiation.StatusNegotiating:      {"in progress", "en cours"},
	negotiation.StatusAwaitingDecision: {"your decision", "à vous de décider"},
	negotiation.StatusAccepted:         {"accepted", "acceptée"},
	negotiation.StatusRejected:         {"refused", "refusée"},
	negotiation.StatusExpired:          {"expired", "expirée"},
	negotiation.StatusCancelled:        {"cancelled", "annulée"},
}

// boardLines lists the negotiations, open ones first, numbering the open requests and the offers that can be decided.
func boardLines(lang string, list []negotiation.Snapshot) (lines []string, offers []domain.ChatNegotiationOffer, requests []string) {
	status := func(s negotiation.Status) string {
		if w, ok := negotiationStatusWords[s]; ok {
			return tr(lang, w[0], w[1])
		}
		return string(s)
	}
	for i := range list {
		snap := &list[i]
		n := snap.Negotiation
		if !n.Status.Open() {
			continue
		}
		requests = append(requests, n.ID)
		lines = append(lines, fmt.Sprintf("%s %d — %d × « %s » : %s", tr(lang, "Request", "Demande"), len(requests), n.Quantity, n.Title, status(n.Status)))
		for _, p := range snap.Participants {
			participant := p
			name := supplierName(lang, &participant)
			offer, counter := snap.OpenOffer(p.ID, negotiation.AuthorSupplier), snap.OpenOffer(p.ID, negotiation.AuthorBuyer)
			switch {
			case offer != nil && p.Status.Active():
				offers = append(offers, domain.ChatNegotiationOffer{NegotiationID: n.ID, ParticipantID: p.ID, OfferID: offer.ID})
				line := fmt.Sprintf("  %s %d · %s : %s %s", tr(lang, "Offer", "Offre"), len(offers), name, negotiation.Money(offer.UnitMinor, n.Currency), tr(lang, "per unit", "l’unité"))
				if offer.DeliveryDays != nil {
					line += fmt.Sprintf(tr(lang, ", delivery %d d", ", livraison %d j"), *offer.DeliveryDays)
				}
				if counter != nil {
					line += fmt.Sprintf(tr(lang, " (countered at %s)", " (contre-proposition à %s)"), negotiation.Money(counter.UnitMinor, n.Currency))
				}
				lines = append(lines, line)
			case p.Status == negotiation.PDeclined:
				lines = append(lines, "  "+name+" : "+tr(lang, "makes no offer", "ne fait pas d’offre"))
			case counter != nil && p.Status.Active():
				lines = append(lines, fmt.Sprintf("  %s : %s %s", name, tr(lang, "counter-offer sent at", "contre-proposition envoyée à"), negotiation.Money(counter.UnitMinor, n.Currency)))
			case p.Status.Active():
				lines = append(lines, "  "+name+" : "+tr(lang, "no answer yet", "pas encore de réponse"))
			}
		}
	}
	closed := 0
	for i := range list {
		n := list[i].Negotiation
		if n.Status.Open() || closed == negotiationsShown {
			continue
		}
		closed++
		lines = append(lines, fmt.Sprintf("%d × « %s » : %s", n.Quantity, n.Title, status(n.Status)))
	}
	return lines, offers, requests
}

// negotiationBoard shows where the person's negotiations stand and how to decide.
func (p *ConversationProcessor) negotiationBoard(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	list, err := p.negotiator.ListForBuyer(ctx, userID)
	if err != nil {
		return p.negotiationFailure(cx, err)
	}
	lines, offers, requests := boardLines(cx.Language, list)
	if len(lines) == 0 {
		cx.Haggle = nil
		return p.negotiationReply(cx, tr(cx.Language, "You have no negotiation yet. ", "Vous n’avez pas encore de négociation. ")+howToNegotiate(cx.Language))
	}
	var choices []string
	if len(offers) > 0 {
		lines = append(lines, tr(cx.Language, "Write “accept 1”, “reject 1” or “counter 28 for 1”.", "Écrivez « accepter 1 », « refuser 1 » ou « proposer 28 pour 1 »."))
		choices = []string{tr(cx.Language, "Accept 1", "Accepter 1"), tr(cx.Language, "Reject 1", "Refuser 1")}
	}
	if len(requests) > 0 {
		lines = append(lines, tr(cx.Language, "To withdraw a request: “cancel negotiation 1”.", "Pour retirer une demande : « annuler la négociation 1 »."))
	}
	cx.Haggle = nil
	if len(requests) > 0 {
		cx.Haggle = &domain.ChatNegotiation{Step: hagBoard, Offers: offers, Requests: requests}
	}
	return p.negotiationReply(cx, strings.Join(lines, "\n"), choices...)
}

func howToNegotiate(lang string) string {
	return tr(lang, "To negotiate: look for the offer (“I'm looking for a phone”), open it, then tap “"+negotiateButtonEN+"”.",
		"Pour négocier : cherchez l’offre (« je cherche un téléphone »), ouvrez-la, puis touchez « "+negotiateButtonFR+" ».")
}

// negotiationIntro is what "negotiate" answers when no offer is in sight: the negotiations under way, or how to start.
func (p *ConversationProcessor) negotiationIntro(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	if list, err := p.negotiator.ListForBuyer(ctx, userID); err == nil {
		for _, s := range list {
			if s.Negotiation.Status.Open() {
				return p.negotiationBoard(ctx, cx, userID)
			}
		}
	}
	cx.Haggle = nil
	return p.negotiationReply(cx, howToNegotiate(cx.Language))
}

// offerNegotiation puts "negotiate" among the choices shown with an offer that can be negotiated.
func (p *ConversationProcessor) offerNegotiation(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, action *domain.CommerceAction, resp *domain.ConversationResponse) {
	if p.negotiator == nil || p.listings == nil || resp == nil || action.ActionType != domain.ActionGetListing || replyChannel(ctx, conv) != domain.ChannelWhatsApp {
		return
	}
	choices, _ := resp.Metadata["suggestions"].([]string)
	l, ok := resp.Metadata["result_data"].(*domain.Listing)
	if !ok || l == nil || !l.IsPublished() || l.PriceAmount <= 0 || len(choices) < 3 {
		return
	}
	if demo, _ := l.Metadata["demo"].(bool); demo {
		return
	}
	// In place of "something similar": three choices stay buttons.
	updated := append([]string{}, choices...)
	updated[1] = tr(cx.Language, negotiateButtonEN, negotiateButtonFR)
	resp.Metadata["suggestions"] = updated
}
