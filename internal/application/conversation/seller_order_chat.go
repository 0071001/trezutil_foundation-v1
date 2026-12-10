package conversation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/sellerorders"
	"github.com/trezutil/trezutil/internal/domain"
)

// A seller answering their paid orders on WhatsApp: "accepter <ref>", "rupture <ref>", "prête <ref>",
// "remise <ref> <code>", "détails <ref>", "commandes reçues". After each step the next ones are offered as buttons.

// SellerDesk is the seller's paid orders as the chat uses them.
type SellerDesk interface {
	Mine(ctx context.Context, actorID string) ([]domain.SellerOrder, error)
	Find(ctx context.Context, actorID, ref string) (*domain.SellerOrder, error)
	Accept(ctx context.Context, actorID, ref, when string) (*domain.SellerOrder, error)
	Ready(ctx context.Context, actorID, ref string) (*domain.SellerOrder, error)
	Handover(ctx context.Context, actorID, ref, code string) (*domain.SellerOrder, error)
	Refuse(ctx context.Context, actorID, ref, reason string) (*domain.SellerOrder, error)
}

// WithSellerOrders lets sellers answer their orders in the conversation.
func (p *ConversationProcessor) WithSellerOrders(desk SellerDesk) *ConversationProcessor {
	p.sellerDesk = desk
	return p
}

const (
	sellerAskWhen   = "when"
	sellerAskReason = "reason"
	sellerAskText   = "text"
	sellerAskLife   = 15 * time.Minute
)

var (
	sellerOrderRe = regexp.MustCompile(`(?i)^\s*(accepter|accepte|refuser|refuse|rupture|prête|prete|prêt|pret|remise|détails|details|détail|detail)\s+#?([0-9a-f]{6})(?:\s+(.*))?$`)
	sellerListRe  = regexp.MustCompile(`(?i)^\s*(?:(?:mes\s+)?commandes\s+(?:reçues|recues|à\s+servir|a\s+servir|clients?)|mes\s+ventes|orders\s+received)\s*[?.!]*$`)
	sellerWhens   = []string{"Aujourd’hui", "Demain", "Dans 2-3 jours"}
	sellerReasons = []string{"Rupture de stock", "Le prix a changé", "Non, je garde"}
)

// sellerAnswer reads a tapped or typed choice: its number, or its words.
func sellerAnswer(text string, choices []string) (int, bool) {
	norm := func(s string) string {
		return strings.TrimRight(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "'", "’"), ".!")
	}
	for i, c := range choices {
		if norm(text) == norm(c) || norm(text) == fmt.Sprint(i+1) {
			return i, true
		}
	}
	return 0, false
}

func (p *ConversationProcessor) sellerReply(cx *domain.ConversationContext, text string, choices ...string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "seller_orders"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return &ProcessResult{Response: resp, RequiresUserInput: true}
}

// sellerOrderChat handles a seller's answers to their orders. handled is false for the rest, including the
// references that are not theirs and that a restaurant may mean (accepter, refuser, prête).
func (p *ConversationProcessor) sellerOrderChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.sellerDesk == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(req.MessageText)
	answer := func(r *ProcessResult) (*ProcessResult, bool) {
		r.ConversationID = conv.ID
		_ = p.saveContext(ctx, conv.ID, cx)
		return r, true
	}
	if m := sellerOrderRe.FindStringSubmatch(text); m != nil {
		verb, ref, rest := strings.ToLower(m[1]), strings.ToUpper(m[2]), strings.TrimSpace(m[3])
		o, err := p.sellerDesk.Find(ctx, req.Actor.ID, ref)
		if err != nil {
			ours := verb == "rupture" || verb == "remise" || strings.HasPrefix(verb, "d")
			if !ours || !errors.Is(err, domain.ErrSellerOrderNotFound) {
				return nil, false
			}
			return answer(p.sellerReply(cx, fmt.Sprintf(tr(cx.Language,
				"I find no open order %s among yours. Answer from your shop's number or your seller account's.",
				"Je ne trouve pas de commande %s en cours parmi les vôtres. Répondez depuis le numéro de votre boutique ou de votre compte vendeur."), ref)))
		}
		cx.SellerOrder = nil
		return answer(p.sellerCommand(ctx, cx, req.Actor.ID, o, verb, rest))
	}
	if sellerListRe.MatchString(text) {
		list, err := p.sellerDesk.Mine(ctx, req.Actor.ID)
		if err != nil || len(list) == 0 {
			if err != nil {
				return nil, false
			}
			return answer(p.sellerReply(cx, tr(cx.Language, "No order is waiting for you.", "Aucune commande ne vous attend.")))
		}
		return answer(p.sellerList(cx, list))
	}
	ask := cx.SellerOrder
	if ask == nil {
		return nil, false
	}
	cx.SellerOrder = nil // one question, one answer: anything else is a new subject
	if time.Since(time.Unix(ask.At, 0)) <= sellerAskLife {
		switch ask.Ask {
		case sellerAskWhen:
			if i, ok := sellerAnswer(text, sellerWhens); ok {
				return answer(p.sellerAccept(ctx, cx, req.Actor.ID, ask.Ref, strings.ToLower(sellerWhens[i])))
			}
		case sellerAskReason:
			if i, ok := sellerAnswer(text, sellerReasons); ok {
				if i == 2 {
					return answer(p.sellerReply(cx, tr(cx.Language, "Alright, the order stays.", "D’accord, la commande reste."), "accepter "+ask.Ref, "détails "+ask.Ref))
				}
				reason := []string{"article en rupture de stock", "le prix a changé"}[i]
				return answer(p.sellerRefuse(ctx, cx, req.Actor.ID, ask.Ref, reason))
			}
		case sellerAskText:
			if len([]rune(text)) >= 5 && !strings.HasPrefix(text, "@@") && !strings.HasSuffix(text, "?") {
				return answer(p.sellerRefuse(ctx, cx, req.Actor.ID, ask.Ref, text))
			}
		}
	}
	_ = p.saveContext(ctx, conv.ID, cx)
	return nil, false
}

func (p *ConversationProcessor) sellerCommand(ctx context.Context, cx *domain.ConversationContext, actorID string, o *domain.SellerOrder, verb, rest string) *ProcessResult {
	ref := sellerorders.Ref(o.OrderID)
	switch {
	case strings.HasPrefix(verb, "accept"):
		return p.sellerAccept(ctx, cx, actorID, ref, rest)
	case verb == "rupture" || strings.HasPrefix(verb, "refus"):
		if o.Status != domain.SellerOrderNew {
			return p.sellerProblem(cx, ref, o, domain.ErrSellerOrderState)
		}
		if verb != "rupture" && rest != "" {
			return p.sellerRefuse(ctx, cx, actorID, ref, rest)
		}
		cx.SellerOrder = &domain.ChatSellerOrder{Ref: ref, Ask: sellerAskReason, At: time.Now().Unix()}
		return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language,
			"Order %s: why can you not serve it? Choosing a reason cancels it and refunds the buyer. You can also write « refuser %s your reason ».",
			"Commande %s : pourquoi ne pouvez-vous pas la servir ? Choisir un motif l’annule et rembourse l’acheteur. Vous pouvez aussi écrire « refuser %s votre motif »."), ref, ref), sellerReasons...)
	case strings.HasPrefix(verb, "pr"):
		done, err := p.sellerDesk.Ready(ctx, actorID, ref)
		if err != nil {
			return p.sellerProblem(cx, ref, done, err)
		}
		if done.HasDelivery {
			return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Order %s is ready. The courier is being arranged: give the parcel to them.", "Commande %s prête. Le livreur est demandé : remettez-lui le colis."), ref), "détails "+ref)
		}
		return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language,
			"Order %s is ready: the buyer is told. When they come, ask for their 4-digit code and write « remise %s 1234 ».",
			"Commande %s prête : l’acheteur est prévenu. À son arrivée, demandez son code à 4 chiffres et écrivez « remise %s 1234 »."), ref, ref), "détails "+ref)
	case verb == "remise":
		if o.HasDelivery {
			return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Order %s is delivered: the courier closes it with the buyer's code.", "La commande %s est livrée : c’est le livreur qui la clôture avec le code de l’acheteur."), ref))
		}
		if rest == "" {
			return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Ask the buyer for their code, then write « remise %s 1234 ».", "Demandez son code à l’acheteur, puis écrivez « remise %s 1234 »."), ref))
		}
		done, err := p.sellerDesk.Handover(ctx, actorID, ref, rest)
		if err != nil {
			return p.sellerProblem(cx, ref, done, err)
		}
		return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Order %s handed over ✅ The amount is now on your statement.", "Commande %s remise ✅ Le montant est maintenant sur votre relevé."), ref), "commandes reçues")
	default: // details
		how := tr(cx.Language, "collected at your shop", "à retirer chez vous")
		if o.HasDelivery {
			how = tr(cx.Language, "to deliver", "à livrer")
		}
		return p.sellerReply(cx, fmt.Sprintf("%s %s : %s\n%s, %s — %s", tr(cx.Language, "Order", "Commande"), ref, o.Summary,
			sellerorders.Money(o.GoodsMinor, o.Currency), how, sellerState(cx.Language, o.Status)), sellerNext(o)...)
	}
}

func (p *ConversationProcessor) sellerAccept(ctx context.Context, cx *domain.ConversationContext, actorID, ref, when string) *ProcessResult {
	o, err := p.sellerDesk.Accept(ctx, actorID, ref, when)
	if err != nil {
		return p.sellerProblem(cx, ref, o, err)
	}
	if when == "" {
		cx.SellerOrder = &domain.ChatSellerOrder{Ref: ref, Ask: sellerAskWhen, At: time.Now().Unix()}
		return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Order %s accepted, thank you! When will it be ready?", "Commande %s acceptée, merci ! Quand sera-t-elle prête ?"), ref), sellerWhens...)
	}
	return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Noted: order %s ready %s. The buyer is told.", "C’est noté : commande %s prête %s. L’acheteur est prévenu."), ref, when), "prête "+ref, "détails "+ref)
}

func (p *ConversationProcessor) sellerRefuse(ctx context.Context, cx *domain.ConversationContext, actorID, ref, reason string) *ProcessResult {
	o, err := p.sellerDesk.Refuse(ctx, actorID, ref, reason)
	if err != nil {
		return p.sellerProblem(cx, ref, o, err)
	}
	return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language,
		"Order %s cancelled; the buyer is told and refunded. If the item is sold out, remove it or update its stock in your space.",
		"Commande %s annulée ; l’acheteur est prévenu et remboursé. Si l’article est épuisé, retirez-le ou mettez son stock à jour dans votre espace."), ref), "commandes reçues")
}

func (p *ConversationProcessor) sellerList(cx *domain.ConversationContext, list []domain.SellerOrder) *ProcessResult {
	var b strings.Builder
	b.WriteString(tr(cx.Language, "Your orders:\n", "Vos commandes :\n"))
	var choices []string
	for i, o := range list {
		if i == 8 {
			fmt.Fprintf(&b, tr(cx.Language, "… and %d more.\n", "… et %d autres.\n"), len(list)-i)
			break
		}
		fmt.Fprintf(&b, "• %s — %s — %s\n", sellerorders.Ref(o.OrderID), o.Summary, sellerState(cx.Language, o.Status))
		choices = append(choices, "détails "+sellerorders.Ref(o.OrderID))
	}
	return p.sellerReply(cx, strings.TrimRight(b.String(), "\n"), choices...)
}

// sellerProblem says why a step was not done; nothing changed.
func (p *ConversationProcessor) sellerProblem(cx *domain.ConversationContext, ref string, o *domain.SellerOrder, err error) *ProcessResult {
	switch {
	case errors.Is(err, domain.ErrWrongProofCode):
		return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "That code does not match order %s. Do not hand it over; check with the buyer.", "Ce code ne correspond pas à la commande %s. Ne la remettez pas ; vérifiez avec l’acheteur."), ref))
	case errors.Is(err, domain.ErrSellerOrderState) && o != nil:
		return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "Order %s is %s: that step is not possible now.", "La commande %s est %s : cette étape n’est pas possible maintenant."), ref, sellerState(cx.Language, o.Status)), sellerNext(o)...)
	}
	p.logger.Warn().Err(err).Str("ref", ref).Msg("seller order step failed")
	return p.sellerReply(cx, fmt.Sprintf(tr(cx.Language, "I could not do that for order %s. Nothing changed; try again or open your seller space.", "Je n’ai pas pu le faire pour la commande %s. Rien n’a changé ; réessayez ou ouvrez votre espace vendeur."), ref), "détails "+ref)
}

func sellerState(language string, s domain.SellerOrderStatus) string {
	switch s {
	case domain.SellerOrderNew:
		return tr(language, "waiting for your answer", "en attente de votre réponse")
	case domain.SellerOrderAccepted:
		return tr(language, "being prepared", "en préparation")
	case domain.SellerOrderReady:
		return tr(language, "ready", "prête")
	case domain.SellerOrderDone:
		return tr(language, "completed", "terminée")
	}
	return tr(language, "cancelled", "annulée")
}

// sellerNext are the commands that make sense now.
func sellerNext(o *domain.SellerOrder) []string {
	ref := sellerorders.Ref(o.OrderID)
	switch o.Status {
	case domain.SellerOrderNew:
		return []string{"accepter " + ref, "rupture " + ref}
	case domain.SellerOrderAccepted:
		return []string{"prête " + ref}
	case domain.SellerOrderReady:
		if !o.HasDelivery {
			return []string{"remise " + ref}
		}
	}
	return nil
}
