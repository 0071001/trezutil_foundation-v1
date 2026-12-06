package conversation

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/commerce"
	"github.com/trezutil/trezutil/internal/domain"
)

// Paying an order without leaving WhatsApp: the network, the number to debit and
// the payer's name and e-mail are asked, the payment is confirmed, then the
// operator asks for the PIN on the payer's phone. A PIN or a card number is never
// asked for here.

// The steps of a checkout.
const (
	stepOffer      = "offer" // "pay now?"
	stepNetwork    = "network"
	stepPhone      = "phone"
	stepOtherPhone = "other_phone"
	stepName       = "name"
	stepEmail      = "email"
	stepConfirm    = "confirm"
	stepWaiting    = "waiting" // the request is on the payer's phone
	stepLater      = "later"   // only "pay" resumes
)

// Response metadata read by the WhatsApp channel.
const (
	CheckoutKey     = "checkout"      // the step the reply is at
	PaymentWatchKey = "payment_watch" // a PaymentWatch to report on
)

// PaymentWatch is a payment waiting for the payer, to be reported when it ends.
type PaymentWatch struct {
	UserID, OrganizationID, OrderID, PaymentID, Language string
}

// CustomerDirectory reads the person paying.
type CustomerDirectory interface {
	FindByID(ctx context.Context, id string) (*domain.User, error)
}

const (
	checkoutQuestionLife = 30 * time.Minute
	checkoutLife         = 24 * time.Hour
	// minimumCDF is the smallest mobile money payment SasPay takes, in centimes.
	minimumCDF = 79900
	// unnamedCustomer is the name of an account nobody has named yet.
	unnamedCustomer = "Trezutil user"
)

var (
	payWordRe   = regexp.MustCompile(`(?i)\b(?:pay(?:er|ez|e|ment)?|paie(?:ment|r)?|r[ée]essayer|retry|try again)\b`)
	laterRe     = regexp.MustCompile(`(?i)\b(?:plus tard|later|annuler|annule|cancel|stop)\b`)
	checkWordRe = regexp.MustCompile(`(?i)\b(?:v[ée]rifier|v[ée]rifie|statut|status|check)\b`)
	pinLikeRe   = regexp.MustCompile(`^\s*\d{4,6}\s*$`)
	congoPhone  = regexp.MustCompile(`^\+243\d{9}$`)
	cardWordRe  = regexp.MustCompile(`(?i)\b(?:carte|card|visa|mastercard)\b`)
)

var payNetworks = []struct{ id, name, match string }{
	{"vodacom_cd", "M-Pesa", `m[\s-]?pesa|vodacom`},
	{"airtel_cd", "Airtel Money", `airtel`},
	{"orange_cd", "Orange Money", `orange`},
}

func networkIn(text string) (id string, ok bool) {
	for _, n := range payNetworks {
		if regexp.MustCompile(`(?i)\b(?:` + n.match + `)`).MatchString(text) {
			return n.id, true
		}
	}
	return "", false
}

func networkName(id string) string {
	for _, n := range payNetworks {
		if n.id == id {
			return n.name
		}
	}
	return id
}

// congoNumber puts a typed number in the form +243XXXXXXXXX.
func congoNumber(text string) (string, bool) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, text)
	digits = strings.TrimPrefix(digits, "00")
	switch {
	case len(digits) == 10 && digits[0] == '0':
		digits = "243" + digits[1:]
	case len(digits) == 9:
		digits = "243" + digits
	}
	phone := "+" + digits
	return phone, congoPhone.MatchString(phone)
}

// payLink is where the order can also be paid, by card among others.
func (p *ConversationProcessor) payLink(orderID string) string {
	if p.webURL == "" {
		return ""
	}
	return p.webURL + "/purchases/" + url.PathEscape(orderID)
}

func (p *ConversationProcessor) amount(c *domain.CheckoutState) string {
	return formatPrice(float64(c.AmountMinor)/100, c.Currency)
}

// checkoutReply builds a checkout reply with the choices to offer.
func checkoutReply(cx *domain.ConversationContext, en, fr string, choices ...string) *domain.ConversationResponse {
	resp := domain.NewConversationResponse(tr(cx.Language, en, fr), cx.Language)
	resp.Metadata["source"] = "checkout"
	if cx.Checkout != nil {
		resp.Metadata[CheckoutKey] = cx.Checkout.Step
	}
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return resp
}

// offerPayment proposes to pay a new order here and now.
func (p *ConversationProcessor) offerPayment(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, action *domain.CommerceAction, resp *domain.ConversationResponse, result *commerce.ExecuteResult) {
	if action.ActionType != domain.ActionCreateOrder || resp == nil {
		return
	}
	data, _ := result.Data["data"].(map[string]interface{})
	orderID, _ := data["order_id"].(string)
	orgID, _ := data["organization_id"].(string)
	total, _ := data["total"].(domain.Money)
	// When the seller delivers, the way the goods reach the buyer is chosen first; the payment is offered after.
	if p.startShipping(ctx, cx, resp, orderID, orgID, total) {
		return
	}
	p.proposePayment(ctx, conv, cx, resp, orderID, orgID, total)
}

// proposePayment adds to a reply the offer to pay an order by mobile money, and reports whether it could be made.
func (p *ConversationProcessor) proposePayment(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, resp *domain.ConversationResponse, orderID, orgID string, total domain.Money) bool {
	if p.payments == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || orderID == "" || orgID == "" || total.AmountMinor <= 0 {
		return false
	}
	currency := strings.ToUpper(total.Currency)
	if (currency != "CDF" && currency != "USD") || (currency == "CDF" && total.AmountMinor < minimumCDF) {
		return false // not payable by mobile money: the link to the site remains
	}
	cx.Checkout = &domain.CheckoutState{Step: stepOffer, OrderID: orderID, OrganizationID: orgID,
		AmountMinor: total.AmountMinor, Currency: currency, UpdatedAt: time.Now().Unix()}
	resp.Text += "\n" + fmt.Sprintf(tr(cx.Language, "Total: %s. Pay now by mobile money, without leaving WhatsApp?",
		"Total : %s. Payer maintenant par mobile money, sans quitter WhatsApp ?"), p.amount(cx.Checkout))
	resp.Metadata[CheckoutKey] = stepOffer
	resp.Metadata["suggestions"] = []string{tr(cx.Language, "Pay now", "Payer maintenant"), tr(cx.Language, "Later", "Plus tard")}
	return true
}

// continueCheckout reads a message as part of the payment under way. handled is
// false when the message is about something else.
func (p *ConversationProcessor) continueCheckout(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (result *ProcessResult, handled bool) {
	c := cx.Checkout
	if p.payments == nil || c == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || cx.HasPendingConfirmation() || cx.HasMissingParameters() {
		return nil, false
	}
	age := time.Since(time.Unix(c.UpdatedAt, 0))
	if age > checkoutLife {
		cx.Checkout = nil
		_ = p.saveContext(ctx, conv.ID, cx)
		return nil, false
	}
	if age > checkoutQuestionLife && c.Step != stepWaiting && c.Step != stepLater {
		c.Step = stepLater
	}
	resp := p.checkoutStep(ctx, cx, req, strings.TrimSpace(req.MessageText))
	c.UpdatedAt = time.Now().Unix()
	_ = p.saveContext(ctx, conv.ID, cx)
	if resp == nil {
		return nil, false
	}
	return &ProcessResult{ConversationID: conv.ID, Response: resp, RequiresUserInput: true}, true
}

// checkoutStep answers one message, or returns nil when it is about something else.
func (p *ConversationProcessor) checkoutStep(ctx context.Context, cx *domain.ConversationContext, req *ProcessRequest, text string) *domain.ConversationResponse {
	c := cx.Checkout
	words := len(strings.Fields(text))
	leave := func() *domain.ConversationResponse {
		if c.Step != stepWaiting {
			c.Step = stepLater
		}
		return nil
	}
	later := func() *domain.ConversationResponse {
		c.Step = stepLater
		link := p.payLink(c.OrderID)
		if link != "" {
			link = "\n" + link
		}
		return checkoutReply(cx, "No problem, nothing was debited. Write “pay” when you're ready, or pay on the website:"+link,
			"Pas de souci, rien n’a été débité. Écrivez « payer » quand vous voulez, ou payez sur le site :"+link)
	}

	if c.Step != stepOtherPhone && pinLikeRe.MatchString(text) {
		return checkoutReply(cx, "Never send me your PIN. Type it only in your operator's request on your phone.",
			"Ne m’envoyez jamais votre code PIN. Saisissez-le seulement dans la demande de votre opérateur, sur votre téléphone.")
	}
	if isNewRequest(text) {
		return leave()
	}

	switch c.Step {
	case stepOffer:
		switch {
		case laterRe.MatchString(text) || (words <= 3 && isNegative(text)):
			return later()
		case payWordRe.MatchString(text) || (words <= 3 && isAffirmative(text)):
			return p.askNetwork(cx)
		}
		return leave()
	case stepLater:
		if words <= 5 && payWordRe.MatchString(text) && !laterRe.MatchString(text) {
			return p.askNetwork(cx)
		}
		return nil
	case stepWaiting:
		if words <= 5 && (checkWordRe.MatchString(text) || payWordRe.MatchString(text) || isAffirmative(text)) {
			resp := p.checkPayment(ctx, cx, req.Actor.ID)
			// Refused, and the person asked to pay: straight to the next try.
			if cx.Checkout != nil && c.Step == stepOffer && payWordRe.MatchString(text) {
				return p.askNetwork(cx)
			}
			return resp
		}
		return nil
	}

	if laterRe.MatchString(text) {
		return later()
	}
	switch c.Step {
	case stepNetwork:
		if id, ok := networkIn(text); ok {
			c.Network = id
			return p.askPhone(ctx, cx, req.Actor.ID)
		}
		if cardWordRe.MatchString(text) {
			c.Step = stepLater
			return checkoutReply(cx, "Cards are paid on the website, never in this chat:\n"+p.payLink(c.OrderID),
				"La carte se paie sur le site, jamais dans cette conversation :\n"+p.payLink(c.OrderID))
		}
		if isNegative(text) {
			return later()
		}
		if words > 3 {
			return leave()
		}
		return p.askNetwork(cx)
	case stepPhone, stepOtherPhone:
		if phone, ok := congoNumber(text); ok {
			c.Phone = phone
			return p.askPayer(ctx, cx, req.Actor.ID)
		}
		if c.Step == stepPhone {
			lower := strings.ToLower(text)
			if strings.Contains(lower, "autre") || strings.Contains(lower, "other") {
				c.Step = stepOtherPhone
				return checkoutReply(cx, "Send the number to debit (for example 081 234 5678).", "Envoyez le numéro à débiter (par exemple 081 234 5678).")
			}
			if user := p.customer(ctx, req.Actor.ID); user != nil && (strings.Contains(lower, "ce num") || strings.Contains(lower, "this number") || isAffirmative(text)) {
				if phone, ok := congoNumber(user.Phone); ok {
					c.Phone = phone
					return p.askPayer(ctx, cx, req.Actor.ID)
				}
				c.Step = stepOtherPhone
				return checkoutReply(cx, "Your WhatsApp number isn't a Congolese mobile money number. Send the number to debit.",
					"Votre numéro WhatsApp n’est pas un numéro mobile money congolais. Envoyez le numéro à débiter.")
			}
		}
		if words > 6 {
			return leave()
		}
		c.Step = stepOtherPhone
		return checkoutReply(cx, "I need a Congolese number, for example 081 234 5678.", "Il me faut un numéro congolais, par exemple 081 234 5678.")
	case stepName:
		parts := strings.Fields(text)
		if len(parts) >= 2 && len(parts) <= 6 && len(text) <= 100 && !strings.ContainsAny(text, "0123456789@?") {
			c.FirstName, c.LastName = parts[0], strings.Join(parts[1:], " ")
			return p.askPayer(ctx, cx, req.Actor.ID)
		}
		if words > 6 {
			return leave()
		}
		return checkoutReply(cx, "Please send your first name and your last name.", "Envoyez votre prénom et votre nom.")
	case stepEmail:
		if address, err := mail.ParseAddress(text); err == nil && address.Address == text && strings.Contains(text[strings.LastIndex(text, "@")+1:], ".") {
			c.Email = text
			return p.askConfirmation(cx)
		}
		if words > 2 {
			return leave()
		}
		return checkoutReply(cx, "That e-mail address isn't complete. For example name@gmail.com.", "Cette adresse e-mail n’est pas complète. Par exemple nom@gmail.com.")
	case stepConfirm:
		switch {
		case isNegative(text):
			return later()
		case isAffirmative(text):
			return p.pay(ctx, cx, req.Actor.ID)
		}
		if words > 3 {
			return leave()
		}
		return p.askConfirmation(cx)
	}
	return nil
}

func (p *ConversationProcessor) customer(ctx context.Context, id string) *domain.User {
	if p.customers == nil {
		return nil
	}
	user, err := p.customers.FindByID(ctx, id)
	if err != nil {
		return nil
	}
	return user
}

func (p *ConversationProcessor) askNetwork(cx *domain.ConversationContext) *domain.ConversationResponse {
	cx.Checkout.Step = stepNetwork
	cardEN, cardFR := "", ""
	if link := p.payLink(cx.Checkout.OrderID); link != "" {
		cardEN, cardFR = "\nBy card, on the website: "+link, "\nPar carte, sur le site : "+link
	}
	return checkoutReply(cx, "Which mobile money do you pay with?"+cardEN, "Avec quel mobile money payez-vous ?"+cardFR,
		"M-Pesa", "Airtel Money", "Orange Money")
}

func (p *ConversationProcessor) askPhone(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	cx.Checkout.Step = stepPhone
	if user := p.customer(ctx, userID); user != nil {
		if phone, ok := congoNumber(user.Phone); ok {
			return checkoutReply(cx, "Which number should be debited? Your WhatsApp number is "+phone+".",
				"Quel numéro débiter ? Votre numéro WhatsApp est le "+phone+".",
				tr(cx.Language, "This number", "Ce numéro"), tr(cx.Language, "Another number", "Autre numéro"))
		}
	}
	cx.Checkout.Step = stepOtherPhone
	return checkoutReply(cx, "Send the number to debit (for example 081 234 5678).", "Envoyez le numéro à débiter (par exemple 081 234 5678).")
}

// askPayer asks for what the payment provider requires and the account lacks.
func (p *ConversationProcessor) askPayer(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	c := cx.Checkout
	if user := p.customer(ctx, userID); user != nil {
		if parts := strings.Fields(user.DisplayName); c.FirstName == "" && user.DisplayName != unnamedCustomer && len(parts) >= 2 {
			c.FirstName, c.LastName = parts[0], strings.Join(parts[1:], " ")
		}
		if c.Email == "" && user.Email != nil {
			c.Email = *user.Email
		}
	}
	switch {
	case c.FirstName == "" || c.LastName == "":
		c.Step = stepName
		return checkoutReply(cx, "What are your first and last name? The payment service requires them.",
			"Quels sont votre prénom et votre nom ? Le service de paiement les demande.")
	case c.Email == "":
		c.Step = stepEmail
		return checkoutReply(cx, "And your e-mail address, for the receipt?", "Et votre adresse e-mail, pour le reçu ?")
	}
	return p.askConfirmation(cx)
}

func (p *ConversationProcessor) askConfirmation(cx *domain.ConversationContext) *domain.ConversationResponse {
	c := cx.Checkout
	c.Step, c.Token = stepConfirm, "pay-"+domain.NewID()
	details := []interface{}{p.amount(c), networkName(c.Network), c.Phone, c.FirstName + " " + c.LastName, c.Email}
	resp := checkoutReply(cx, fmt.Sprintf("Pay %s with %s from %s?\nName: %s\nReceipt: %s\nFees may be added to the amount debited.", details...),
		fmt.Sprintf("Payer %s avec %s depuis le %s ?\nNom : %s\nReçu : %s\nDes frais peuvent s’ajouter au montant débité.", details...))
	resp.SetConfirmation(domain.ConversationConfirmation{ActionID: c.Token, Summary: "checkout"})
	return resp
}

func (p *ConversationProcessor) pay(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	c := cx.Checkout
	c.Token = ""
	payment, err := p.payments.Start(ctx, domain.ChatPaymentOrder{
		UserID: userID, OrganizationID: c.OrganizationID, OrderID: c.OrderID,
		Amount: domain.NewMoney(c.AmountMinor, c.Currency), Network: c.Network,
		Phone: c.Phone, FirstName: c.FirstName, LastName: c.LastName, Email: c.Email,
		IdempotencyKey: fmt.Sprintf("wa-%s-%d", c.OrderID, c.Attempt),
	})
	link := p.payLink(c.OrderID)
	switch {
	case errors.Is(err, domain.ErrOrderNotPayable):
		c.Step = stepLater
		return checkoutReply(cx, "A payment is already under way for this order, or it is already paid. Check it here:\n"+link,
			"Un paiement est déjà en cours pour cette commande, ou elle est déjà réglée. Vérifiez ici :\n"+link)
	case errors.Is(err, domain.ErrNoProvidersAvailable):
		cx.Checkout = nil
		return checkoutReply(cx, "Online payment isn't available for this seller yet. Your order is saved; nothing was debited.",
			"Le paiement en ligne n’est pas encore disponible pour ce vendeur. Votre commande est enregistrée ; rien n’a été débité.")
	case err != nil:
		// The outcome is unknown: the same attempt is asked again, never a second one.
		p.logger.Warn().Err(err).Str("order_id", c.OrderID).Msg("Chat payment not confirmed as started")
		c.Step = stepOffer
		return checkoutReply(cx, "I couldn't confirm that the payment started. If a request reaches your phone you may approve it; otherwise tap “Try again”.",
			"Je n’ai pas pu confirmer le démarrage du paiement. Si une demande arrive sur votre téléphone, vous pouvez la valider ; sinon, touchez « Réessayer ».",
			tr(cx.Language, "Try again", "Réessayer"), tr(cx.Language, "Later", "Plus tard"))
	}
	c.PaymentID = payment.ID
	if payment.Paid() || payment.Refused() {
		return p.paymentOutcome(cx, payment)
	}
	c.Step = stepWaiting
	more := ""
	if payment.Instructions != "" {
		more += "\n" + payment.Instructions
	}
	if payment.Charged != "" && strings.Trim(payment.Fee, "0.") != "" {
		more += "\n" + fmt.Sprintf(tr(cx.Language, "Debited: %s %s (fees: %s).", "Montant débité : %s %s (dont frais : %s)."), payment.Charged, c.Currency, payment.Fee)
	}
	resp := checkoutReply(cx, "A payment request was sent to "+c.Phone+". Approve it with your PIN in your operator's window. Never send me your PIN."+more,
		"Une demande de paiement a été envoyée au "+c.Phone+". Validez-la avec votre code PIN dans la fenêtre de votre opérateur. Ne m’envoyez jamais votre PIN."+more,
		tr(cx.Language, "Check", "Vérifier"))
	resp.Metadata[PaymentWatchKey] = PaymentWatch{UserID: userID, OrganizationID: c.OrganizationID, OrderID: c.OrderID, PaymentID: payment.ID, Language: cx.Language}
	return resp
}

func (p *ConversationProcessor) checkPayment(ctx context.Context, cx *domain.ConversationContext, userID string) *domain.ConversationResponse {
	c := cx.Checkout
	payment, err := p.payments.Status(ctx, userID, c.OrganizationID, c.PaymentID)
	if err != nil {
		p.logger.Warn().Err(err).Str("order_id", c.OrderID).Msg("Chat payment status not read")
		return checkoutReply(cx, "I can't check the payment right now. Try again in a moment.", "Je n’arrive pas à vérifier le paiement pour l’instant. Réessayez dans un instant.",
			tr(cx.Language, "Check", "Vérifier"))
	}
	if payment.Paid() || payment.Refused() {
		return p.paymentOutcome(cx, payment)
	}
	return checkoutReply(cx, "The payment is still waiting for your approval on your phone.", "Le paiement attend encore votre validation sur votre téléphone.",
		tr(cx.Language, "Check", "Vérifier"))
}

func (p *ConversationProcessor) paymentOutcome(cx *domain.ConversationContext, payment domain.ChatPayment) *domain.ConversationResponse {
	c := cx.Checkout
	if payment.Paid() {
		link := p.payLink(c.OrderID)
		cx.Checkout = nil
		return checkoutReply(cx, "Payment received ✅ Thank you! Follow your order:\n"+link, "Paiement reçu ✅ Merci ! Suivez votre commande :\n"+link)
	}
	c.Step, c.PaymentID = stepOffer, ""
	c.Attempt++
	return checkoutReply(cx, "The payment didn't go through: it was refused, cancelled or not approved in time.",
		"Le paiement n’a pas abouti : il a été refusé, annulé ou n’a pas été validé à temps.",
		tr(cx.Language, "Try again", "Réessayer"), tr(cx.Language, "Later", "Plus tard"))
}
