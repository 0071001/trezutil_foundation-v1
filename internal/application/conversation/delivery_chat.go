package conversation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
)

// Deliveries on WhatsApp, for the buyer waiting for a parcel and for the courier carrying it. The engine is the
// website's (application/delivery); the chat only asks it and answers. Every command is one message with its answer:
// nothing is left half-done between two messages. A courier moves a parcel with plain words ("prendre 3f9a", "en
// route", "livré 4821"); the buyer asks "où est ma livraison" and gets the status, the code to give and the live map.

// DeliveryDesk is the delivery engine as the chat uses it.
type DeliveryDesk interface {
	ActiveForBuyer(ctx context.Context, buyerID string) (*delivery.Detail, string, error)
	Options(ctx context.Context, organizationID string) (*delivery.Options, error)
	Attach(ctx context.Context, buyerID, orderID string, in delivery.PlaceInput) (*domain.Order, *domain.Delivery, error)
	MyCourier(ctx context.Context, userID string) (*domain.Courier, error)
	SetOnline(ctx context.Context, userID string, online bool) (*domain.Courier, error)
	Board(ctx context.Context, userID string) ([]delivery.BoardItem, error)
	Claim(ctx context.Context, userID, deliveryID string) (*domain.Delivery, error)
	PickUp(ctx context.Context, userID, deliveryID string) (*domain.Delivery, error)
	Confirm(ctx context.Context, userID, deliveryID, code string) (*domain.Delivery, error)
	Missed(ctx context.Context, userID, deliveryID, reason string) (*domain.Delivery, error)
	MyDeliveries(ctx context.Context, userID string, activeOnly bool) ([]*domain.Delivery, error)
	ReportPosition(ctx context.Context, userID, deliveryID string, lat, lng float64, accuracyM int) error
	TrackURL(deliveryID, party string) string
}

// WithDeliveries lets parcels be followed and carried from WhatsApp.
func (p *ConversationProcessor) WithDeliveries(desk DeliveryDesk) *ConversationProcessor {
	p.deliveryDesk = desk
	return p
}

// LocationPrefix starts the text a shared WhatsApp location is turned into: "@@location -4.32 15.31".
const LocationPrefix = "@@location "

var (
	whereIsMyParcelRe = regexp.MustCompile(`(?i)(?:\boù\s+(?:est|en\s+est)\s+(?:ma|mon|le|la)\s+(?:livraison|colis|commande)|\b(?:ma|mon)\s+(?:livraison|colis)\b|\bsuivre\s+(?:ma|mon|la)\s+(?:livraison|colis|commande)|\b(?:mon\s+)?code\s+(?:de\s+)?(?:remise|livraison)\b|\bwhere\s+is\s+my\s+(?:parcel|delivery|order)\b|\btrack\s+my\s+(?:parcel|delivery)\b)`)
	myDeliveriesRe    = regexp.MustCompile(`(?i)^\s*(?:mes\s+)?(?:livraisons|courses)\s*[?.!]*$`)
	takeRe            = regexp.MustCompile(`(?i)^\s*(?:je\s+)?(?:prends?|prendre|take)\s+(?:la\s+)?(?:course\s+)?#?([0-9a-f]{3,8})\s*[.!]*$`)
	goOnlineRe        = regexp.MustCompile(`(?i)^\s*(?:je\s+suis\s+)?(?:en\s+ligne|disponible|go\s+online)\s*[.!]*$`)
	goOfflineRe       = regexp.MustCompile(`(?i)^\s*(?:je\s+(?:ne\s+suis\s+plus|suis\s+pas)\s+disponible|hors\s+ligne|indisponible|go\s+offline)\s*[.!]*$`)
	onMyWayRe         = regexp.MustCompile(`(?i)^\s*(?:je\s+suis\s+)?(?:en\s+route|parti|j'ai\s+(?:le\s+)?colis|r[ée]cup[ée]r[ée]|picked\s*up|on\s+my\s+way)\s*[.!]*$`)
	deliveredRe       = regexp.MustCompile(`(?i)^\s*(?:livr[ée]e?|delivered|code)\s*:?\s*(\d{4})\s*[.!]*$`)
	bareCodeRe        = regexp.MustCompile(`^\s*(\d{4})\s*$`)
	missedRe          = regexp.MustCompile(`(?i)^\s*(?:manqu[ée]e?|[ée]chec|missed|failed)\s*:?\s*(.*)$`)
	locationTextRe    = regexp.MustCompile(`^@@location\s+(-?\d+(?:\.\d+)?)\s+(-?\d+(?:\.\d+)?)\s*$`)
)

func shortID(id string) string {
	if len(id) <= 4 {
		return strings.ToLower(id)
	}
	return strings.ToLower(id[len(id)-4:])
}

func (p *ConversationProcessor) deliveryReply(cx *domain.ConversationContext, text string, choices ...string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "delivery"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return &ProcessResult{Response: resp}
}

// deliveryChat answers the messages about a parcel. It returns false for everything else, which goes on its way.
func (p *ConversationProcessor) deliveryChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.deliveryDesk == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(strings.ReplaceAll(req.MessageText, "’", "'"))
	userID := req.Actor.ID
	answer := func(r *ProcessResult) (*ProcessResult, bool) {
		r.ConversationID = conv.ID
		return r, true
	}

	if m := locationTextRe.FindStringSubmatch(text); m != nil {
		return answer(p.deliveryLocation(ctx, cx, userID, m[1], m[2]))
	}

	// The delivery of an order being placed.
	if cx.Shipping != nil {
		if result, ok := p.shippingStep(ctx, conv, cx, req, text); ok {
			return answer(result)
		}
	}

	// The buyer, asking after the parcel.
	if whereIsMyParcelRe.MatchString(text) {
		return answer(p.deliveryBuyerStatus(ctx, cx, userID))
	}

	// The courier: only a person with a courier profile has these commands; for anyone else they are ordinary words.
	courier, err := p.deliveryDesk.MyCourier(ctx, userID)
	if err != nil || courier == nil {
		return nil, false
	}
	switch {
	case goOnlineRe.MatchString(text):
		return answer(p.deliveryOnline(ctx, cx, userID, true))
	case goOfflineRe.MatchString(text):
		return answer(p.deliveryOnline(ctx, cx, userID, false))
	case myDeliveriesRe.MatchString(text):
		return answer(p.deliveryCourierBoard(ctx, cx, userID))
	case takeRe.MatchString(text):
		return answer(p.deliveryTake(ctx, cx, userID, takeRe.FindStringSubmatch(text)[1]))
	case onMyWayRe.MatchString(text):
		return answer(p.deliveryStep(ctx, cx, userID, domain.ParcelAssigned, ""))
	}
	if m := deliveredRe.FindStringSubmatch(text); m != nil {
		return answer(p.deliveryStep(ctx, cx, userID, domain.ParcelInTransit, m[1]))
	}
	if m := missedRe.FindStringSubmatch(text); m != nil {
		return answer(p.deliveryMissed(ctx, cx, userID, strings.TrimSpace(m[1])))
	}
	// A bare four-digit code is the handover code, but only while a parcel is in transit with this courier.
	if m := bareCodeRe.FindStringSubmatch(text); m != nil {
		if list, err := p.deliveryDesk.MyDeliveries(ctx, userID, true); err == nil {
			for _, d := range list {
				if d.Status == domain.ParcelInTransit {
					return answer(p.deliveryStep(ctx, cx, userID, domain.ParcelInTransit, m[1]))
				}
			}
		}
	}
	return nil, false
}

func (p *ConversationProcessor) deliveryFailure(cx *domain.ConversationContext, err error) *ProcessResult {
	switch {
	case errors.Is(err, domain.ErrHandoverCodeWrong):
		return p.deliveryReply(cx, tr(cx.Language, "That code is wrong. Ask the buyer for the code he received on WhatsApp.", "Ce code est faux. Demandez à l’acheteur le code reçu sur WhatsApp."))
	case errors.Is(err, domain.ErrHandoverLocked):
		return p.deliveryReply(cx, tr(cx.Language, "Too many wrong codes: this delivery is locked. Contact Trezutil support.", "Trop de codes faux : cette livraison est bloquée. Contactez le support Trezutil."))
	case errors.Is(err, domain.ErrDeliveryTaken):
		return p.deliveryReply(cx, tr(cx.Language, "Another courier took it first.", "Un autre livreur l’a prise avant vous."), "Livraisons")
	case errors.Is(err, domain.ErrCourierBusy):
		return p.deliveryReply(cx, fmt.Sprintf(tr(cx.Language, "You already hold %d deliveries: finish one first.", "Vous avez déjà %d livraisons en cours : terminez-en une d’abord."), domain.MaxCourierOpen))
	case errors.Is(err, domain.ErrCourierNotApproved):
		return p.deliveryReply(cx, tr(cx.Language, "Your courier profile is not approved yet.", "Votre profil de livreur n’est pas encore approuvé."))
	case errors.Is(err, domain.ErrInvalidDeliveryStep):
		return p.deliveryReply(cx, tr(cx.Language, "That step is not possible now.", "Cette étape n’est pas possible maintenant."), "Livraisons")
	case errors.Is(err, domain.ErrInvalidDelivery):
		return p.deliveryReply(cx, err.Error())
	case errors.Is(err, domain.ErrDeliveryNotFound), errors.Is(err, domain.ErrCourierNotServingZone):
		return p.deliveryReply(cx, tr(cx.Language, "I find no such delivery for you.", "Je ne trouve pas cette livraison pour vous."), "Livraisons")
	}
	return p.deliveryReply(cx, tr(cx.Language, "Something went wrong. Try again in a moment.", "Un problème est survenu. Réessayez dans un instant."))
}

// ---- the buyer

func (p *ConversationProcessor) deliveryBuyerStatus(ctx context.Context, cx *domain.ConversationContext, userID string) *ProcessResult {
	det, link, err := p.deliveryDesk.ActiveForBuyer(ctx, userID)
	if errors.Is(err, domain.ErrDeliveryNotFound) {
		return p.deliveryReply(cx, tr(cx.Language, "You have no delivery on its way right now.", "Vous n’avez aucune livraison en cours pour le moment."), "Mes commandes")
	}
	if err != nil {
		return p.deliveryFailure(cx, err)
	}
	d := det.Delivery
	var b strings.Builder
	fmt.Fprintf(&b, "%s : %s", tr(cx.Language, "Your delivery", "Votre livraison"), d.Status.Label())
	if det.Courier != nil {
		fmt.Fprintf(&b, "\n%s : %s (%s)", tr(cx.Language, "Courier", "Livreur"), det.Courier.Name, det.Courier.Phone)
	} else if d.CarrierName != "" {
		fmt.Fprintf(&b, "\n%s : %s (%s)", tr(cx.Language, "Carried by", "Livré par"), d.CarrierName, d.CarrierPhone)
	}
	if d.Status == domain.ParcelAssigned || d.Status == domain.ParcelInTransit {
		fmt.Fprintf(&b, "\n%s : %s\n%s", tr(cx.Language, "Handover code", "Code de remise"), det.Code,
			tr(cx.Language, "Give it only when you receive the parcel.", "Ne le donnez qu’au moment de recevoir le colis."))
		if link != "" {
			fmt.Fprintf(&b, "\n%s : %s", tr(cx.Language, "Follow it live", "Suivre en direct"), link)
		}
		b.WriteString("\n" + tr(cx.Language, "You can also send me your location (📎 > Location) so the courier finds you.", "Vous pouvez aussi m’envoyer votre position (📎 > Position) pour que le livreur vous trouve."))
	}
	return p.deliveryReply(cx, b.String())
}

// deliveryLocation takes a shared location: from the buyer it is where to deliver, from the courier where he is.
func (p *ConversationProcessor) deliveryLocation(ctx context.Context, cx *domain.ConversationContext, userID, latText, lngText string) *ProcessResult {
	lat, _ := strconv.ParseFloat(latText, 64)
	lng, _ := strconv.ParseFloat(lngText, 64)
	if det, _, err := p.deliveryDesk.ActiveForBuyer(ctx, userID); err == nil {
		if err := p.deliveryDesk.ReportPosition(ctx, userID, det.Delivery.ID, lat, lng, 0); err == nil {
			return p.deliveryReply(cx, tr(cx.Language, "Got your position: the courier can see where you are.", "Position reçue : le livreur voit où vous êtes."))
		} else if !errors.Is(err, domain.ErrInvalidDeliveryStep) {
			return p.deliveryFailure(cx, err)
		}
		return p.deliveryReply(cx, tr(cx.Language, "Your parcel has no courier yet: send your position once it is on its way.", "Votre colis n’a pas encore de livreur : envoyez votre position quand il sera en route."))
	}
	if list, err := p.deliveryDesk.MyDeliveries(ctx, userID, true); err == nil && len(list) > 0 {
		var last error
		for _, d := range list {
			if last = p.deliveryDesk.ReportPosition(ctx, userID, d.ID, lat, lng, 0); last == nil {
				return p.deliveryReply(cx, tr(cx.Language, "Position received: the buyer sees you on the map.", "Position reçue : l’acheteur vous voit sur la carte."))
			}
		}
		return p.deliveryFailure(cx, last)
	}
	return p.deliveryReply(cx, tr(cx.Language, "I have no delivery to use your position for.", "Je n’ai pas de livraison pour laquelle utiliser votre position."))
}

// ---- the courier

func (p *ConversationProcessor) deliveryOnline(ctx context.Context, cx *domain.ConversationContext, userID string, online bool) *ProcessResult {
	if _, err := p.deliveryDesk.SetOnline(ctx, userID, online); err != nil {
		return p.deliveryFailure(cx, err)
	}
	if online {
		return p.deliveryReply(cx, tr(cx.Language, "You are online: new deliveries in your zones will be sent to you here.", "Vous êtes en ligne : les nouvelles courses de vos zones vous seront envoyées ici."), "Livraisons")
	}
	return p.deliveryReply(cx, tr(cx.Language, "You are offline. Write “online” when you are available again.", "Vous êtes hors ligne. Écrivez « en ligne » quand vous êtes de nouveau disponible."))
}

func (p *ConversationProcessor) deliveryCourierBoard(ctx context.Context, cx *domain.ConversationContext, userID string) *ProcessResult {
	var b strings.Builder
	active, _ := p.deliveryDesk.MyDeliveries(ctx, userID, true)
	for _, d := range active {
		b.WriteString(p.courierJob(cx, userID, d) + "\n\n")
	}
	board, err := p.deliveryDesk.Board(ctx, userID)
	if err != nil {
		return p.deliveryFailure(cx, err)
	}
	var choices []string
	if len(board) == 0 {
		if len(active) == 0 {
			courier, _ := p.deliveryDesk.MyCourier(ctx, userID)
			if courier != nil && !courier.Online {
				return p.deliveryReply(cx, tr(cx.Language, "You are offline. Write “online” to receive deliveries.", "Vous êtes hors ligne. Écrivez « en ligne » pour recevoir des courses."), "En ligne")
			}
			return p.deliveryReply(cx, tr(cx.Language, "No delivery is waiting in your zones. I will message you when one comes.", "Aucune course n’attend dans vos zones. Je vous écris dès qu’il y en a une."))
		}
		return p.deliveryReply(cx, strings.TrimSpace(b.String()))
	}
	b.WriteString(tr(cx.Language, "Deliveries waiting:", "Courses disponibles :") + "\n")
	for i, item := range board {
		if i == 5 {
			break
		}
		fmt.Fprintf(&b, "• %s — %s %.2f %s — %s « prendre %s »\n", item.ZoneName, tr(cx.Language, "you earn", "gain"), float64(item.PayoutMinor)/100, item.Currency, tr(cx.Language, "write", "écrivez"), shortID(item.ID))
		choices = append(choices, "Prendre "+shortID(item.ID))
	}
	return p.deliveryReply(cx, strings.TrimSpace(b.String()), choices...)
}

// courierJob words one delivery a courier holds: where to go, whom to call, what to write next.
func (p *ConversationProcessor) courierJob(cx *domain.ConversationContext, userID string, d *domain.Delivery) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s — %s\n%s : %s\n%s : %s (%s)", tr(cx.Language, "Delivery", "Livraison"), shortID(d.ID), d.Status.Label(),
		tr(cx.Language, "Address", "Adresse"), d.Address, tr(cx.Language, "Receiver", "Destinataire"), d.ReceiverName, d.ReceiverPhone)
	if d.Note != "" {
		fmt.Fprintf(&b, "\nNote : %s", d.Note)
	}
	switch d.Status {
	case domain.ParcelAssigned:
		b.WriteString("\n" + tr(cx.Language, "When you have the parcel, write “on my way”.", "Quand vous avez le colis, écrivez « en route »."))
	case domain.ParcelInTransit:
		b.WriteString("\n" + tr(cx.Language, "On handover, write “delivered” followed by the buyer's 4-digit code.", "À la remise, écrivez « livré » suivi du code à 4 chiffres de l’acheteur."))
	}
	if link := p.deliveryDesk.TrackURL(d.ID, domain.PartyCourier); link != "" && (d.Status == domain.ParcelAssigned || d.Status == domain.ParcelInTransit) {
		fmt.Fprintf(&b, "\n%s : %s", tr(cx.Language, "Map and live position", "Carte et position en direct"), link)
	}
	return b.String()
}

func (p *ConversationProcessor) deliveryTake(ctx context.Context, cx *domain.ConversationContext, userID, short string) *ProcessResult {
	board, err := p.deliveryDesk.Board(ctx, userID)
	if err != nil {
		return p.deliveryFailure(cx, err)
	}
	var match []delivery.BoardItem
	for _, item := range board {
		if strings.HasSuffix(strings.ToLower(item.ID), strings.ToLower(short)) {
			match = append(match, item)
		}
	}
	switch len(match) {
	case 0:
		return p.deliveryReply(cx, tr(cx.Language, "That delivery is no longer waiting.", "Cette course n’est plus disponible."), "Livraisons")
	case 1:
	default:
		return p.deliveryReply(cx, tr(cx.Language, "Several deliveries match: write more of its code.", "Plusieurs courses correspondent : écrivez plus de son code."))
	}
	d, err := p.deliveryDesk.Claim(ctx, userID, match[0].ID)
	if err != nil {
		return p.deliveryFailure(cx, err)
	}
	return p.deliveryReply(cx, tr(cx.Language, "It is yours.\n", "C’est à vous.\n")+p.courierJob(cx, userID, d), "En route")
}

// deliveryStep moves the courier's parcel: "on my way" takes the one assigned, "delivered 1234" hands over the one in
// transit. from says which status the parcel must have; when the courier holds several, the oldest of that status moves.
func (p *ConversationProcessor) deliveryStep(ctx context.Context, cx *domain.ConversationContext, userID string, from domain.DeliveryStatus, code string) *ProcessResult {
	list, err := p.deliveryDesk.MyDeliveries(ctx, userID, true)
	if err != nil {
		return p.deliveryFailure(cx, err)
	}
	var target *domain.Delivery
	for _, d := range list {
		if d.Status == from {
			target = d // the list is newest first: keep going to end on the oldest
		}
	}
	if target == nil {
		return p.deliveryReply(cx, tr(cx.Language, "You have no delivery at that step.", "Vous n’avez aucune livraison à cette étape."), "Livraisons")
	}
	if from == domain.ParcelAssigned {
		d, err := p.deliveryDesk.PickUp(ctx, userID, target.ID)
		if err != nil {
			return p.deliveryFailure(cx, err)
		}
		return p.deliveryReply(cx, tr(cx.Language, "Good, the buyer is told you are on your way.\n", "Bien, l’acheteur est prévenu que vous êtes en route.\n")+p.courierJob(cx, userID, d))
	}
	if _, err := p.deliveryDesk.Confirm(ctx, userID, target.ID, code); err != nil {
		return p.deliveryFailure(cx, err)
	}
	return p.deliveryReply(cx, tr(cx.Language, "Delivered, thank you! Your earnings are recorded.", "Livré, merci ! Votre gain est enregistré."), "Livraisons")
}

func (p *ConversationProcessor) deliveryMissed(ctx context.Context, cx *domain.ConversationContext, userID, reason string) *ProcessResult {
	list, err := p.deliveryDesk.MyDeliveries(ctx, userID, true)
	if err != nil {
		return p.deliveryFailure(cx, err)
	}
	for _, d := range list {
		if d.Status == domain.ParcelInTransit {
			if reason == "" {
				return p.deliveryReply(cx, tr(cx.Language, "Say why: “missed nobody at the address”.", "Dites pourquoi : « manqué personne à l’adresse »."))
			}
			if _, err := p.deliveryDesk.Missed(ctx, userID, d.ID, reason); err != nil {
				return p.deliveryFailure(cx, err)
			}
			return p.deliveryReply(cx, tr(cx.Language, "Noted. The seller and the buyer are told.", "C’est noté. Le vendeur et l’acheteur sont prévenus."), "Livraisons")
		}
	}
	return p.deliveryReply(cx, tr(cx.Language, "You have no parcel on the road.", "Vous n’avez aucun colis en route."), "Livraisons")
}
