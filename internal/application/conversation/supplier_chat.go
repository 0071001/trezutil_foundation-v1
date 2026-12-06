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

// A supplier answering price requests on WhatsApp. The engine is the website's: it checks that the person answers for
// the business, and never shows who the buyer is or what they would accept. Nothing is sent, accepted or declined
// without a yes to a sentence saying what will happen.

// SupplierDesk is the negotiation engine as a supplier uses it.
type SupplierDesk interface {
	Inbox(ctx context.Context, userID string) ([]negotiation.Snapshot, error)
	SupplierGet(ctx context.Context, userID, participantID string) (*negotiation.Snapshot, error)
	SupplierOffer(ctx context.Context, userID, participantID string, req negotiation.OfferRequest) (*negotiation.Snapshot, error)
	SupplierAcceptCounter(ctx context.Context, userID, participantID string) (*negotiation.Snapshot, error)
	SupplierDecline(ctx context.Context, userID, participantID, reason string) (*negotiation.Snapshot, error)
}

// WithSupplierDesk lets suppliers answer price requests from WhatsApp.
func (p *ConversationProcessor) WithSupplierDesk(desk SupplierDesk) *ConversationProcessor {
	p.supplierDesk = desk
	return p
}

// The steps of a supplier's answer.
const (
	supList           = "list"
	supDetail         = "detail"
	supPrice          = "price"
	supDelivery       = "delivery"
	supConfirmOffer   = "confirm_offer"
	supConfirmCounter = "confirm_counter"
	supConfirmDecline = "confirm_decline"
)

const (
	supplierRequestsShown = 8
	// supplierOfferDays is how long an offer sent from the chat stays valid.
	supplierOfferDays = 7
	// supplierStarter is the welcome menu's entry for the requests received.
	supplierStarter = "requests"
)

var (
	myRequestsRe     = regexp.MustCompile(`(?i)^\s*(?:(?:mes|les)\s+demandes(?:\s+(?:de\s+prix|re[çc]ues))?|demandes\s+(?:de\s+prix|re[çc]ues)|my\s+(?:price\s+)?requests)\s*[?.!]*$`)
	openRequestRe    = regexp.MustCompile(`(?i)^\s*(?:r[ée]pondre\s+(?:[àa]\s+)?(?:la\s+)?(?:demande\s+)?|(?:voir\s+)?(?:la\s+)?demande\s+|answer\s+)(\d{1,2})\s*$`)
	supplierOfferRe  = regexp.MustCompile(`(?i)^\s*(?:offre|offrir|offer)\s+(\d[\d .,]*?(?:\s*(?:usd|us\$|\$|cdf|fc|dollars?|francs?))?)\s+(?:pour|sur|for)\s+(?:la\s+)?(?:demande\s+|request\s+)?(\d{1,2})\s*[.!]*$`)
	declineRequestRe = regexp.MustCompile(`(?i)^\s*(?:d[ée]cliner?|decline)(?:\s+(?:la\s+)?(?:demande\s*|request\s*)?(\d{1,2}))?\s*[.!]*$`)
	acceptCounterRe  = regexp.MustCompile(`(?i)^\s*(?:accepter?\s+(?:la\s+)?(?:contre[- ]?proposition|ce\s+prix)|accept\s+(?:the\s+)?(?:counter(?:[- ]?offer)?|this\s+price))(?:\s+(\d{1,2}))?\s*[.!]*$`)
	makeOfferRe      = regexp.MustCompile(`(?i)^\s*(?:faire\s+une\s+offre|proposer\s+un\s+prix|make\s+an?\s+offer)\s*[.!]*$`)
	skipRe           = regexp.MustCompile(`(?i)^\s*(?:passer|aucun|sans|skip|none)\s*[.!]*$`)
	deliveryAnswerRe = regexp.MustCompile(`(?i)^\s*(\d{1,3})\s*(?:j|jours?|days?)?\s*[.!]*$`)
)

// startsSupplier reports whether a message is one of the supplier's commands.
func startsSupplier(text string) bool {
	text = strings.ReplaceAll(text, "’", "'")
	return myRequestsRe.MatchString(text) || supplierOfferRe.MatchString(text) || openRequestRe.MatchString(text) ||
		declineRequestRe.MatchString(text) || acceptCounterRe.MatchString(text)
}

// waitsForSupplier reports whether the supplier of a request, as seen by them, has something to answer.
func waitsForSupplier(s negotiation.Snapshot) bool {
	if len(s.Participants) == 0 || !s.Negotiation.Status.Open() {
		return false
	}
	status := s.Participants[0].Status
	return status == negotiation.PInvited || status == negotiation.PCountered
}

// supplierChat answers what concerns the price requests a business received. handled is false for any other message.
func (p *ConversationProcessor) supplierChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.supplierDesk == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(strings.ReplaceAll(req.MessageText, "’", "'"))
	if d := cx.SupplierDesk; d != nil && time.Since(time.Unix(d.UpdatedAt, 0)) > negotiationQuestionLife {
		cx.SupplierDesk = nil
		_ = p.saveContext(ctx, conv.ID, cx)
	}
	answer := func(resp *domain.ConversationResponse) (*ProcessResult, bool) {
		desk := cx.SupplierDesk
		dropQuestions(cx)
		cx.SupplierDesk = desk
		cx.CurrentIntent = nil
		if cx.Checkout != nil && cx.Checkout.Step != stepWaiting {
			cx.Checkout.Step = stepLater
		}
		if desk != nil {
			desk.UpdatedAt = time.Now().Unix()
		}
		_ = p.saveContext(ctx, conv.ID, cx)
		return p.negotiationResult(conv, resp), true
	}
	if d := cx.SupplierDesk; d != nil && d.Step != supList {
		if resp := p.supplierStep(ctx, cx, req.Actor.ID, text); resp != nil {
			return answer(resp)
		}
		if !startsSupplier(text) {
			cx.SupplierDesk = nil // about something else: nothing was sent
			_ = p.saveContext(ctx, conv.ID, cx)
		}
	}

	switch {
	case myRequestsRe.MatchString(text):
		return answer(p.supplierBoard(ctx, cx, req.Actor.ID))
	case supplierOfferRe.MatchString(text):
		m := supplierOfferRe.FindStringSubmatch(text)
		return answer(p.openRequest(ctx, cx, req.Actor.ID, m[2], func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.takePrice(cx, s, m[1]) }))
	case openRequestRe.MatchString(text):
		return answer(p.openRequest(ctx, cx, req.Actor.ID, openRequestRe.FindStringSubmatch(text)[1], func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.requestDetail(cx, s) }))
	}
	// A bare "decline" or "accept this price" only answers a request just shown.
	for _, command := range []struct {
		pattern *regexp.Regexp
		then    func(*negotiation.Snapshot) *domain.ConversationResponse
	}{
		{declineRequestRe, func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.askSupplierDecline(cx, s) }},
		{acceptCounterRe, func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.askAcceptCounter(cx, s) }},
	} {
		m := command.pattern.FindStringSubmatch(text)
		if m == nil || (m[1] == "" && cx.SupplierDesk == nil) {
			continue
		}
		return answer(p.openRequest(ctx, cx, req.Actor.ID, m[1], command.then))
	}
	return nil, false
}

// supplierRequests lists the person's requests, those waiting for them first.
func (p *ConversationProcessor) supplierRequests(ctx context.Context, userID string) (waiting, others []negotiation.Snapshot, err error) {
	list, err := p.supplierDesk.Inbox(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	for _, s := range list {
		if len(s.Participants) == 0 {
			continue
		}
		if waitsForSupplier(s) {
			waiting = append(waiting, s)
		} else {
			others = append(others, s)
		}
	}
	return waiting, others, nil
}

func requestLine(lang string, s *negotiation.Snapshot) string {
	n, part := s.Negotiation, s.Participants[0]
	line := fmt.Sprintf("%d × « %s » — %s %s", n.Quantity, part.ListingTitle, tr(lang, "listed", "affiché"), negotiation.Money(part.ListUnitMinor, n.Currency))
	if counter := s.OpenOffer(part.ID, negotiation.AuthorBuyer); counter != nil {
		line += fmt.Sprintf(tr(lang, " — counter-offer: %s per unit", " — contre-proposition : %s l’unité"), negotiation.Money(counter.UnitMinor, n.Currency))
	}
	return line
}

var supplierStatusWords = map[negotiation.ParticipantStatus][2]string{
	negotiation.PResponded: {"your offer is with the buyer", "votre offre est chez l’acheteur"},
	negotiation.PDeclined:  {"declined", "déclinée"},
	negotiation.PAccepted:  {"your offer was accepted", "votre offre a été retenue"},
	negotiation.PRejected:  {"not retained", "non retenue"},
	negotiation.PExpired:   {"expired", "expirée"},
}

// supplierBoard shows the requests waiting for an answer, numbered, and what became of the others.
func (p *ConversationProcessor) supplierBoard(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	cx.SupplierDesk = nil
	waiting, others, err := p.supplierRequests(ctx, userID)
	if err != nil {
		return p.supplierFailure(cx, err)
	}
	if len(waiting) == 0 && len(others) == 0 {
		return p.negotiationReply(cx, tr(cx.Language, "No price request for your business. Requests are sent to the businesses whose offers a buyer negotiates; write from the number of your account.",
			"Aucune demande de prix pour votre entreprise. Elles arrivent quand un acheteur négocie une de vos offres ; écrivez depuis le numéro de votre compte."))
	}
	var lines, choices, ids []string
	for i := range waiting {
		if i == supplierRequestsShown {
			break
		}
		s := &waiting[i]
		ids = append(ids, s.Participants[0].ID)
		lines = append(lines, fmt.Sprintf("%s %d : %s (%s %s)", tr(cx.Language, "Request", "Demande"), i+1, requestLine(cx.Language, s),
			tr(cx.Language, "before", "avant le"), s.Negotiation.Deadline.In(platformZone).Format("02/01 15:04")))
		choices = append(choices, fmt.Sprintf(tr(cx.Language, "Answer %d", "Répondre %d"), i+1))
	}
	if len(waiting) == 0 {
		lines = append(lines, tr(cx.Language, "Nothing is waiting for your answer.", "Rien n’attend votre réponse."))
	}
	for i := range others {
		if i == negotiationsShown {
			break
		}
		s := &others[i]
		part := s.Participants[0]
		state := string(part.Status)
		if w, ok := supplierStatusWords[part.Status]; ok {
			state = tr(cx.Language, w[0], w[1])
		}
		lines = append(lines, fmt.Sprintf("%d × « %s » : %s", s.Negotiation.Quantity, part.ListingTitle, state))
	}
	if len(ids) > 0 {
		cx.SupplierDesk = &domain.ChatSupplierDesk{Step: supList, Requests: ids}
	}
	return p.negotiationReply(cx, strings.Join(lines, "\n"), choices...)
}

// openRequest finds the request named by number (or the only one) and continues with it.
func (p *ConversationProcessor) openRequest(ctx context.Context, cx *domain.ConversationContext, userID, number string, then func(*negotiation.Snapshot) *domain.ConversationResponse) *domain.ConversationResponse {
	var ids []string
	current := ""
	if d := cx.SupplierDesk; d != nil {
		ids, current = d.Requests, d.Participant
	}
	if len(ids) == 0 {
		waiting, _, err := p.supplierRequests(ctx, userID)
		if err != nil {
			return p.supplierFailure(cx, err)
		}
		for i := range waiting {
			if i < supplierRequestsShown {
				ids = append(ids, waiting[i].Participants[0].ID)
			}
		}
	}
	id := ""
	switch n, _ := strconv.Atoi(number); {
	case number != "" && n >= 1 && n <= len(ids):
		id = ids[n-1]
	case number == "" && current != "":
		id = current
	case number == "" && len(ids) == 1:
		id = ids[0]
	default:
		return p.supplierBoard(ctx, cx, userID)
	}
	snap, err := p.supplierDesk.SupplierGet(ctx, userID, id)
	if err != nil {
		cx.SupplierDesk = nil
		return p.supplierFailure(cx, err)
	}
	if len(snap.Participants) == 0 || !snap.Negotiation.Status.Open() || !snap.Participants[0].Status.Active() {
		cx.SupplierDesk = nil
		return p.negotiationReply(cx, tr(cx.Language, "This request is closed. Write “my requests” to see what's current.", "Cette demande est close. Écrivez « mes demandes » pour voir la situation."))
	}
	cx.SupplierDesk = &domain.ChatSupplierDesk{Step: supDetail, Requests: ids, Participant: id}
	return then(snap)
}

func (p *ConversationProcessor) requestDetail(cx *domain.ConversationContext, s *negotiation.Snapshot) *domain.ConversationResponse {
	part := s.Participants[0]
	choices := []string{tr(cx.Language, "Make an offer", "Faire une offre")}
	if s.OpenOffer(part.ID, negotiation.AuthorBuyer) != nil {
		choices = append(choices, tr(cx.Language, "Accept this price", "Accepter ce prix"))
	}
	choices = append(choices, tr(cx.Language, "Decline", "Décliner"))
	text := requestLine(cx.Language, s) + "\n" + fmt.Sprintf(tr(cx.Language, "Answer before %s.", "Répondez avant le %s."), s.Negotiation.Deadline.In(platformZone).Format("02/01 à 15:04"))
	if mine := s.OpenOffer(part.ID, negotiation.AuthorSupplier); mine != nil {
		text += "\n" + fmt.Sprintf(tr(cx.Language, "Your last offer: %s per unit.", "Votre dernière offre : %s l’unité."), negotiation.Money(mine.UnitMinor, s.Negotiation.Currency))
	}
	return p.negotiationReply(cx, text, choices...)
}

// takePrice reads the unit price offered, then asks for the delivery time.
func (p *ConversationProcessor) takePrice(cx *domain.ConversationContext, s *negotiation.Snapshot, said string) *domain.ConversationResponse {
	currency := s.Negotiation.Currency
	price, wrong, ok := readPrice(said, currency)
	if !ok || wrong {
		cx.SupplierDesk.Step = supPrice
		return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "I need one unit price in %s, for example 30.", "Il me faut un prix à l’unité en %s, par exemple 30."), currency))
	}
	cx.SupplierDesk.Step, cx.SupplierDesk.PriceMinor = supDelivery, price
	return p.negotiationReply(cx, tr(cx.Language, "Delivery time in days? (or “skip”)", "Délai de livraison en jours ? (ou « passer »)"), "1", "3", tr(cx.Language, "Skip", "Passer"))
}

func (p *ConversationProcessor) awaitSupplierYes(cx *domain.ConversationContext, step, text string) *domain.ConversationResponse {
	cx.SupplierDesk.Step, cx.SupplierDesk.Token = step, "sup-"+domain.NewID()
	resp := p.negotiationReply(cx, text)
	resp.SetConfirmation(domain.ConversationConfirmation{ActionID: cx.SupplierDesk.Token, Summary: "supplier"})
	return resp
}

func (p *ConversationProcessor) askSendOffer(cx *domain.ConversationContext, s *negotiation.Snapshot) *domain.ConversationResponse {
	d, part := cx.SupplierDesk, s.Participants[0]
	delivery := ""
	if d.Days != nil {
		delivery = fmt.Sprintf(tr(cx.Language, ", delivery in %d day(s)", ", livraison sous %d jour(s)"), *d.Days)
	}
	return p.awaitSupplierYes(cx, supConfirmOffer, fmt.Sprintf(tr(cx.Language,
		"Send this offer to the buyer?\n%d × « %s » at %s per unit%s.\nIt binds you for %d days.",
		"Envoyer cette offre à l’acheteur ?\n%d × « %s » à %s l’unité%s.\nElle vous engage pendant %d jours."),
		s.Negotiation.Quantity, part.ListingTitle, negotiation.Money(d.PriceMinor, s.Negotiation.Currency), delivery, supplierOfferDays))
}

func (p *ConversationProcessor) askAcceptCounter(cx *domain.ConversationContext, s *negotiation.Snapshot) *domain.ConversationResponse {
	part := s.Participants[0]
	counter := s.OpenOffer(part.ID, negotiation.AuthorBuyer)
	if counter == nil {
		return p.negotiationReply(cx, tr(cx.Language, "There is no counter-offer on this request.", "Aucune contre-proposition n’attend sur cette demande."), tr(cx.Language, "Make an offer", "Faire une offre"))
	}
	return p.awaitSupplierYes(cx, supConfirmCounter, fmt.Sprintf(tr(cx.Language,
		"Offer %d × « %s » at %s per unit, the buyer's counter-offer? The buyer still decides.",
		"Proposer %d × « %s » à %s l’unité, comme la contre-proposition ? L’acheteur décide ensuite."),
		s.Negotiation.Quantity, part.ListingTitle, negotiation.Money(counter.UnitMinor, s.Negotiation.Currency)))
}

func (p *ConversationProcessor) askSupplierDecline(cx *domain.ConversationContext, s *negotiation.Snapshot) *domain.ConversationResponse {
	return p.awaitSupplierYes(cx, supConfirmDecline, fmt.Sprintf(tr(cx.Language, "Decline the request for %d × « %s »? You will not be able to answer it again.",
		"Décliner la demande pour %d × « %s » ? Vous ne pourrez plus y répondre."), s.Negotiation.Quantity, s.Participants[0].ListingTitle))
}

// bareCommand reports a command that names no request number: it is about the one being answered.
func bareCommand(pattern *regexp.Regexp, text string) bool {
	m := pattern.FindStringSubmatch(text)
	return m != nil && m[1] == ""
}

// supplierStep reads the answer to the question waiting, or returns nil when the message is about something else.
func (p *ConversationProcessor) supplierStep(ctx context.Context, cx *domain.ConversationContext, userID, text string) *domain.ConversationResponse {
	d := cx.SupplierDesk
	words := len(strings.Fields(text))
	confirming := d.Token != "" && strings.HasPrefix(d.Step, "confirm_")
	if abandonRe.MatchString(text) || (confirming && isNegative(text) && words <= 3) {
		cx.SupplierDesk = nil
		return p.negotiationReply(cx, tr(cx.Language, "No problem — nothing was sent.", "Pas de souci — rien n’a été envoyé."))
	}
	// A command naming a request by its number, or any other command, is read afresh.
	if startsSupplier(text) && !bareCommand(declineRequestRe, text) && !bareCommand(acceptCounterRe, text) {
		return nil
	}
	load := func() (*negotiation.Snapshot, *domain.ConversationResponse) {
		snap, err := p.supplierDesk.SupplierGet(ctx, userID, d.Participant)
		if err != nil {
			cx.SupplierDesk = nil
			return nil, p.supplierFailure(cx, err)
		}
		if len(snap.Participants) == 0 || !snap.Negotiation.Status.Open() || !snap.Participants[0].Status.Active() {
			cx.SupplierDesk = nil
			return nil, p.negotiationReply(cx, tr(cx.Language, "This request is closed. Nothing was sent.", "Cette demande est close. Rien n’a été envoyé."))
		}
		return snap, nil
	}
	if confirming {
		if isAffirmative(text) && words <= 4 {
			return p.supplierCarryOut(ctx, cx, userID)
		}
		if words > 3 {
			return nil
		}
		resp := p.negotiationReply(cx, tr(cx.Language, "Just a quick yes or no, please — shall I go ahead?", "Juste un oui ou un non, s’il vous plaît — je continue ?"))
		resp.SetConfirmation(domain.ConversationConfirmation{ActionID: d.Token, Summary: "supplier"})
		return resp
	}
	other := words > 6 || isNewRequest(text) || serviceTopicOf(text) != topicNone
	switch d.Step {
	case supDetail:
		var then func(*negotiation.Snapshot) *domain.ConversationResponse
		switch {
		case makeOfferRe.MatchString(text):
			then = func(s *negotiation.Snapshot) *domain.ConversationResponse {
				d.Step = supPrice
				return p.negotiationReply(cx, fmt.Sprintf(tr(cx.Language, "Your unit price, in %s?", "Votre prix à l’unité, en %s ?"), s.Negotiation.Currency))
			}
		case acceptCounterRe.MatchString(text):
			then = func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.askAcceptCounter(cx, s) }
		case declineRequestRe.MatchString(text):
			then = func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.askSupplierDecline(cx, s) }
		case !other && priceNumberRe.MatchString(text):
			then = func(s *negotiation.Snapshot) *domain.ConversationResponse { return p.takePrice(cx, s, text) }
		default:
			return nil
		}
		snap, failed := load()
		if failed != nil {
			return failed
		}
		return then(snap)
	case supPrice:
		if !priceNumberRe.MatchString(text) && other {
			return nil
		}
		snap, failed := load()
		if failed != nil {
			return failed
		}
		return p.takePrice(cx, snap, text)
	case supDelivery:
		m := deliveryAnswerRe.FindStringSubmatch(text)
		if m == nil && !skipRe.MatchString(text) {
			if other {
				return nil
			}
			return p.negotiationReply(cx, tr(cx.Language, "A number of days, or “skip”.", "Un nombre de jours, ou « passer »."), "1", "3", tr(cx.Language, "Skip", "Passer"))
		}
		d.Days = nil
		if m != nil {
			days, _ := strconv.Atoi(m[1])
			if days > 365 {
				return p.negotiationReply(cx, tr(cx.Language, "At most 365 days.", "365 jours au plus."))
			}
			d.Days = &days
		}
		snap, failed := load()
		if failed != nil {
			return failed
		}
		return p.askSendOffer(cx, snap)
	}
	return nil
}

// supplierCarryOut does what was just confirmed.
func (p *ConversationProcessor) supplierCarryOut(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	d := cx.SupplierDesk
	step := d.Step
	d.Token = ""
	cx.SupplierDesk = nil
	var snap *negotiation.Snapshot
	var err error
	switch step {
	case supConfirmOffer:
		snap, err = p.supplierDesk.SupplierOffer(ctx, userID, d.Participant, negotiation.OfferRequest{
			UnitPrice: math.Round(float64(d.PriceMinor)) / 100, DeliveryDays: d.Days, ValidDays: supplierOfferDays})
	case supConfirmCounter:
		snap, err = p.supplierDesk.SupplierAcceptCounter(ctx, userID, d.Participant)
	case supConfirmDecline:
		snap, err = p.supplierDesk.SupplierDecline(ctx, userID, d.Participant, "")
	default:
		return p.negotiationReply(cx, tr(cx.Language, "Nothing was changed.", "Rien n’a été modifié."))
	}
	if err != nil {
		return p.supplierFailure(cx, err)
	}
	mine := tr(cx.Language, "My requests", "Mes demandes")
	if step == supConfirmDecline {
		return p.negotiationReply(cx, tr(cx.Language, "Request declined. The buyer is told.", "Demande déclinée. L’acheteur en est informé."), mine)
	}
	text := tr(cx.Language, "Offer sent ✅ The buyer decides; write “my requests” to follow it.", "Offre envoyée ✅ L’acheteur décide ; écrivez « mes demandes » pour la suivre.")
	if step == supConfirmOffer && snap != nil && len(snap.Participants) > 0 {
		// The engine may counter at once on the buyer's behalf.
		if counter := snap.OpenOffer(snap.Participants[0].ID, negotiation.AuthorBuyer); counter != nil {
			text = fmt.Sprintf(tr(cx.Language, "Offer sent ✅ A counter-offer came back at once: %s per unit.", "Offre envoyée ✅ Une contre-proposition revient aussitôt : %s l’unité."),
				negotiation.Money(counter.UnitMinor, snap.Negotiation.Currency))
			cx.SupplierDesk = &domain.ChatSupplierDesk{Step: supDetail, Participant: snap.Participants[0].ID}
			return p.negotiationReply(cx, text, tr(cx.Language, "Accept this price", "Accepter ce prix"), tr(cx.Language, "Make an offer", "Faire une offre"), tr(cx.Language, "Decline", "Décliner"))
		}
	}
	return p.negotiationReply(cx, text, mine)
}

func (p *ConversationProcessor) supplierFailure(cx *domain.ConversationContext, err error) *domain.ConversationResponse {
	var invalidField *negotiation.InvalidError
	say := func(en, fr string) *domain.ConversationResponse {
		return p.negotiationReply(cx, tr(cx.Language, en, fr))
	}
	switch {
	case errors.Is(err, negotiation.ErrNotFound), errors.Is(err, negotiation.ErrForbidden):
		return say("This request isn't one your account can answer. Nothing was sent.", "Votre compte ne peut pas répondre à cette demande. Rien n’a été envoyé.")
	case errors.Is(err, negotiation.ErrClosed):
		return say("This request is closed. Nothing was sent.", "Cette demande est close. Rien n’a été envoyé.")
	case errors.Is(err, negotiation.ErrConflict):
		return say("The request changed meanwhile. Nothing was sent; write “my requests” to see it.", "La demande a changé entre-temps. Rien n’a été envoyé ; écrivez « mes demandes » pour la revoir.")
	case errors.As(err, &invalidField):
		return say("That answer isn't possible on this request. Nothing was sent.", "Cette réponse n’est pas possible sur cette demande. Rien n’a été envoyé.")
	}
	p.logger.Error().Err(err).Msg("Supplier answer from the chat failed")
	return say("I couldn't complete that. Check “my requests” before trying again.", "Je n’ai pas pu terminer. Vérifiez « mes demandes » avant de réessayer.")
}

// hasPriceRequests reports whether the person has received requests, so that the menu offers them.
func (p *ConversationProcessor) hasPriceRequests(ctx context.Context, userID string) bool {
	if p.supplierDesk == nil || userID == "" {
		return false
	}
	list, err := p.supplierDesk.Inbox(ctx, userID)
	return err == nil && len(list) > 0
}
