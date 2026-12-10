package conversation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/signup"
	"github.com/trezutil/trezutil/internal/application/supplieronboarding"
	"github.com/trezutil/trezutil/internal/domain"
)

// Registering on WhatsApp. The number is proven by the channel, so nothing is asked about it. A buyer gives a name; a
// supplier gives the business name, the commune and the activity, reads the terms and says yes.

// SignupDesk is registration as the chat uses it.
type SignupDesk interface {
	Account(ctx context.Context, userID string) (*signup.Account, error)
	SetName(ctx context.Context, userID, name string) error
	RegisterSupplier(ctx context.Context, userID, business, area, activity string) error
	OpenShop(ctx context.Context, userID string) error
}

// WithSignup lets people register in the conversation.
func (p *ConversationProcessor) WithSignup(desk SignupDesk) *ConversationProcessor {
	p.signupDesk = desk
	return p
}

const (
	signupKind     = "kind"
	signupName     = "name"
	signupBusiness = "business"
	signupArea     = "area"
	signupActivity = "activity"
	signupConfirm  = "confirm"
	signupShop     = "shop"
	signupLife     = 30 * time.Minute
)

var (
	signupRe         = regexp.MustCompile(`(?i)^\s*(?:(?:je\s+(?:veux|voudrais|souhaite)\s+)?(?:m['’]\s*inscrire|s['’]\s*inscrire|inscription|créer\s+(?:un|mon)\s+compte|creer\s+(?:un|mon)\s+compte|ouvrir\s+un\s+compte)|sign\s*up|register)\s*[.!]*$`)
	signupSupplierRe = regexp.MustCompile(`(?i)^\s*(?:(?:je\s+(?:veux|voudrais|souhaite)\s+)?(?:devenir\s+(?:fournisseur|vendeur|vendeuse|marchand)|(?:m['’]\s*inscrire|s['’]\s*inscrire)\s+(?:comme|en\s+tant\s+que)\s+(?:fournisseur|vendeur|vendeuse)|inscrire\s+(?:mon|ma)\s+(?:entreprise|commerce|boutique|magasin|restaurant|activité))|inscription\s+(?:fournisseur|vendeur)|become\s+a\s+(?:seller|supplier))\s*[.!]*$`)
	signupShopRe     = regexp.MustCompile(`(?i)^\s*(?:créer|creer|ouvrir)\s+(?:ma|la)\s+boutique\s*[.!]*$`)
	signupYesRe      = regexp.MustCompile(`(?i)^\s*(?:oui|ok|yes|d['’]accord|je\s+confirme|confirmer)\s*[.!]*$`)
	signupRedoRe     = regexp.MustCompile(`(?i)^\s*(?:corriger|modifier|non)\s*[.!]*$`)
)

// startsSignup reports whether a message asks to register.
func startsSignup(text string) bool {
	return signupRe.MatchString(text) || signupSupplierRe.MatchString(text) || signupShopRe.MatchString(text)
}

func (p *ConversationProcessor) signupReply(cx *domain.ConversationContext, text string, choices ...string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "signup"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return &ProcessResult{Response: resp, RequiresUserInput: true}
}

func (p *ConversationProcessor) legalLink(page string) string {
	if p.webURL == "" {
		return ""
	}
	return " " + p.webURL + "/legal/" + page
}

// signupChat reads the messages of a registration. handled is false for the rest; a question or a photo in the middle
// goes its usual way and the registration waits.
func (p *ConversationProcessor) signupChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.signupDesk == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(req.MessageText)
	answer := func(r *ProcessResult) (*ProcessResult, bool) {
		r.ConversationID = conv.ID
		_ = p.saveContext(ctx, conv.ID, cx)
		return r, true
	}
	if s := cx.Signup; s != nil && time.Since(time.Unix(s.At, 0)) > signupLife {
		cx.Signup = nil
	}
	switch {
	case signupSupplierRe.MatchString(text) || signupShopRe.MatchString(text):
		cx.Signup = &domain.ChatSignup{At: time.Now().Unix()}
		cx.Publishing = nil // the photo is sent again once the shop is open
		return answer(p.signupSupplier(ctx, cx, req.Actor.ID))
	case signupRe.MatchString(text):
		cx.Signup = &domain.ChatSignup{Step: signupKind, At: time.Now().Unix()}
		return answer(p.signupReply(cx, tr(cx.Language,
			"Welcome! This number will be your account. What do you want to do on Trezutil?",
			"Bienvenue ! Ce numéro sera votre compte. Que voulez-vous faire sur Trezutil ?"),
			tr(cx.Language, "Buy", "Acheter"), tr(cx.Language, "Sell", "Vendre")))
	}
	s := cx.Signup
	if s == nil {
		return nil, false
	}
	if cancelPubRe.MatchString(text) {
		cx.Signup = nil
		return answer(p.signupReply(cx, tr(cx.Language, "Alright, nothing was registered.", "D’accord, rien n’a été enregistré.")))
	}
	if strings.HasPrefix(text, "@@") || strings.HasSuffix(text, "?") {
		return nil, false
	}
	s.At = time.Now().Unix()
	switch s.Step {
	case signupKind:
		if i, ok := sellerAnswer(text, []string{tr(cx.Language, "Buy", "Acheter"), tr(cx.Language, "Sell", "Vendre")}); ok {
			if i == 1 {
				return answer(p.signupSupplier(ctx, cx, req.Actor.ID))
			}
			return answer(p.signupBuyer(ctx, cx, req.Actor.ID))
		}
		cx.Signup = nil
		_ = p.saveContext(ctx, conv.ID, cx)
		return nil, false
	case signupName:
		if err := p.signupDesk.SetName(ctx, req.Actor.ID, text); err != nil {
			if errors.Is(err, signup.ErrName) {
				return answer(p.signupReply(cx, tr(cx.Language, "Send your first and last name, please.", "Envoyez votre prénom et votre nom, s’il vous plaît.")))
			}
			return answer(p.signupFailed(cx, err))
		}
		cx.Signup = nil
		return answer(p.signupReply(cx, fmt.Sprintf(tr(cx.Language,
			"Done, %s ✅ Your account is ready. Tell me what you are looking for, or write « j’ai faim » to order a meal.",
			"C’est fait, %s ✅ Votre compte est prêt. Dites-moi ce que vous cherchez, ou écrivez « j’ai faim » pour commander un repas."), strings.Join(strings.Fields(text), " "))))
	case signupBusiness, signupArea, signupActivity:
		value, err := signup.CheckName(text)
		if err != nil {
			return answer(p.signupReply(cx, tr(cx.Language, "I did not understand. Write it in a few words, or « annuler ».", "Je n’ai pas compris. Écrivez-le en quelques mots, ou « annuler ».")))
		}
		switch s.Step {
		case signupBusiness:
			s.Business, s.Step = value, signupArea
			return answer(p.signupReply(cx, tr(cx.Language, "In which commune or town are you?", "Dans quelle commune ou ville êtes-vous ?")))
		case signupArea:
			s.Area, s.Step = value, signupActivity
			return answer(p.signupReply(cx, tr(cx.Language, "What do you sell? (for example: building materials, clothes, meals)", "Que vendez-vous ? (par exemple : matériaux de construction, vêtements, repas)")))
		}
		s.Activity, s.Step = value, signupConfirm
		return answer(p.signupReply(cx, fmt.Sprintf(tr(cx.Language,
			"Check:\n• Business: %s\n• Place: %s\n• Activity: %s\nBy answering yes you accept the supplier terms:%s",
			"Vérifiez :\n• Entreprise : %s\n• Lieu : %s\n• Activité : %s\nEn répondant oui, vous acceptez les conditions fournisseurs :%s"),
			s.Business, s.Area, s.Activity, p.legalLink("fournisseurs")),
			tr(cx.Language, "Yes", "Oui"), tr(cx.Language, "Correct", "Corriger"), tr(cx.Language, "Cancel", "Annuler")))
	case signupConfirm:
		if signupRedoRe.MatchString(text) || strings.EqualFold(text, "correct") {
			s.Step = signupBusiness
			return answer(p.signupReply(cx, tr(cx.Language, "Let us start again. What is the name of your business?", "Reprenons. Quel est le nom de votre entreprise ?")))
		}
		if !signupYesRe.MatchString(text) {
			return nil, false
		}
		err := p.signupDesk.RegisterSupplier(ctx, req.Actor.ID, s.Business, s.Area, s.Activity)
		if err != nil {
			return answer(p.signupFailed(cx, err))
		}
		name := s.Business
		cx.Signup = nil
		return answer(p.signupReply(cx, fmt.Sprintf(tr(cx.Language,
			"%s is registered ✅ and your shop is open.\nSend me a photo of an item to publish it. Paid orders will reach you here.\nYour business is not verified yet: to ask for verification, sign in with this number and add your documents:%s",
			"%s est inscrite ✅ et votre boutique est ouverte.\nEnvoyez-moi la photo d’un article pour le publier. Les commandes payées vous arriveront ici.\nVotre entreprise n’est pas encore vérifiée : pour le demander, connectez-vous avec ce numéro et ajoutez vos documents :%s"),
			name, p.signupLink())))
	case signupShop:
		if !signupYesRe.MatchString(text) {
			cx.Signup = nil
			_ = p.saveContext(ctx, conv.ID, cx)
			return nil, false
		}
		if err := p.signupDesk.OpenShop(ctx, req.Actor.ID); err != nil {
			return answer(p.signupFailed(cx, err))
		}
		cx.Signup = nil
		return answer(p.signupReply(cx, tr(cx.Language, "Your shop is open ✅ Send me a photo of an item to publish it.", "Votre boutique est ouverte ✅ Envoyez-moi la photo d’un article pour le publier.")))
	}
	return nil, false
}

func (p *ConversationProcessor) signupLink() string {
	if p.webURL == "" {
		return ""
	}
	return " " + p.webURL + "/supplier"
}

func (p *ConversationProcessor) signupBuyer(ctx context.Context, cx *domain.ConversationContext, userID string) *ProcessResult {
	a, err := p.signupDesk.Account(ctx, userID)
	if err != nil {
		return p.signupFailed(cx, err)
	}
	if a.Name != "" {
		cx.Signup = nil
		return p.signupReply(cx, fmt.Sprintf(tr(cx.Language, "You are already registered, %s. Tell me what you are looking for.", "Vous êtes déjà inscrit(e), %s. Dites-moi ce que vous cherchez."), a.Name))
	}
	cx.Signup.Step = signupName
	return p.signupReply(cx, fmt.Sprintf(tr(cx.Language,
		"What is your first and last name? By sending it you accept the terms of use:%s",
		"Quels sont votre prénom et votre nom ? En les envoyant, vous acceptez les conditions d’utilisation :%s"), p.legalLink("conditions")))
}

func (p *ConversationProcessor) signupSupplier(ctx context.Context, cx *domain.ConversationContext, userID string) *ProcessResult {
	a, err := p.signupDesk.Account(ctx, userID)
	if err != nil {
		return p.signupFailed(cx, err)
	}
	switch {
	case a.OrganizationID != "" && a.HasShop:
		cx.Signup = nil
		return p.signupReply(cx, fmt.Sprintf(tr(cx.Language, "%s is already registered. Send me a photo of an item to publish it.", "%s est déjà inscrite. Envoyez-moi la photo d’un article pour le publier."), a.Business))
	case a.OrganizationID != "":
		cx.Signup.Step = signupShop
		return p.signupReply(cx, fmt.Sprintf(tr(cx.Language, "%s is registered but has no shop yet. Shall I open it?", "%s est inscrite mais n’a pas encore de boutique. Je l’ouvre ?"), a.Business),
			tr(cx.Language, "Yes", "Oui"), tr(cx.Language, "No", "Non"))
	}
	cx.Signup.Step = signupBusiness
	return p.signupReply(cx, tr(cx.Language, "Three questions and your shop is open. What is the name of your business? (« annuler » to stop)", "Trois questions et votre boutique est ouverte. Quel est le nom de votre entreprise ? (« annuler » pour arrêter)"))
}

func (p *ConversationProcessor) signupFailed(cx *domain.ConversationContext, err error) *ProcessResult {
	cx.Signup = nil
	switch {
	case errors.Is(err, signup.ErrSuspended) || errors.Is(err, supplieronboarding.ErrForbidden):
		return p.signupReply(cx, tr(cx.Language, "This account cannot register. Please contact Trezutil.", "Ce compte ne peut pas s’inscrire. Contactez Trezutil."))
	case errors.Is(err, supplieronboarding.ErrActiveApplication):
		return p.signupReply(cx, tr(cx.Language, "A registration is already in progress for this number:", "Une inscription est déjà en cours pour ce numéro :")+p.signupLink())
	}
	p.logger.Warn().Err(err).Msg("chat registration failed")
	return p.signupReply(cx, tr(cx.Language, "I could not register you just now. Write « devenir fournisseur » or « inscription » to try again.", "Je n’ai pas pu vous inscrire. Écrivez « devenir fournisseur » ou « inscription » pour réessayer."))
}
