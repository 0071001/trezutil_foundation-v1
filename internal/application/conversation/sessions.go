package conversation

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// On WhatsApp a person has one thread, so the web's welcome screen and
// conversation list are offered inside it: a welcome with the same starting
// points when they come back, and the choice to start a new conversation or to
// resume another. The thread's own conversation remembers which one is active.

// MenuKey is the response metadata holding a Menu for the channel to draw.
const MenuKey = "menu"

// Menu is a list of choices under one button.
type Menu struct {
	Button   string
	Sections []MenuSection
}

// MenuSection groups choices under a title.
type MenuSection struct {
	Title string
	Items []MenuItem
}

// MenuItem is one choice; picking it sends Command as a message.
type MenuItem struct {
	Title, Detail, Command string
}

// idleAfter is the silence after which the person is welcomed again.
const idleAfter = 2 * time.Hour

// historyShown is how many past conversations are offered.
const historyShown = 9

// The commands behind the menu's choices; the words after "|" are the same
// commands typed.
const (
	cmdMenu          = "/menu"       // menu | accueil
	cmdNew           = "/nouvelle"   // nouvelle conversation
	cmdConversations = "/historique" // mes conversations | historique
	cmdContinue      = "/continuer"
	cmdResume        = "/reprendre:" // followed by the conversation's ID
	cmdStart         = "/accueil:"   // followed by a starting point
)

// negotiateStarter is the starting point offered when a price can be negotiated from the chat.
const negotiateStarter = "negotiate"

var (
	greetingRe = regexp.MustCompile(`(?i)^\s*(?:bonjour|bonsoir|bjr|salut|slt|coucou|hello|hi|hey|mbote|jambo|menu|accueil|start)(?:\s+trezutil)?[\s!.,👋🙂]*$`)
	typedCmds  = map[string]string{
		"menu": cmdMenu, "accueil": cmdMenu, "aide": cmdMenu, "aidez-moi": cmdMenu, "help": cmdMenu,
		"nouvelle conversation": cmdNew, "new conversation": cmdNew,
		"mes conversations": cmdConversations, "historique": cmdConversations, "my conversations": cmdConversations,
	}
)

// starter is one of the web welcome screen's starting points.
type starter struct {
	key, titleFR, titleEN, detailFR, detailEN, askFR, askEN string
}

var starters = []starter{
	{"supplier", "Trouver un fournisseur", "Find a supplier", "Identifier des partenaires fiables", "Identify reliable partners",
		"Pour quel produit ou service cherchez-vous un fournisseur ?", "Which product or service do you need a supplier for?"},
	{"buy", "Acheter un équipement", "Buy equipment", "Comparer prix et conditions", "Compare prices and terms",
		"Que souhaitez-vous acheter ?", "What would you like to buy?"},
	{"compare", "Comparer des offres", "Compare offers", "Décider avec les bons critères", "Decide on the right criteria",
		"De quels produits ou services voulez-vous comparer les offres ?", "Which products or services do you want to compare offers for?"},
	{"event", "Organiser un événement", "Organise an event", "Coordonner prestataires et budget", "Coordinate providers and budget",
		"De quoi avez-vous besoin pour votre événement ? Par exemple « une salle à Gombe » ou « un traiteur ».",
		"What do you need for your event? For example “a venue in Gombe” or “a caterer”."},
}

type channelKey struct{}

// replyChannel is the channel the person writes from, which a resumed web
// conversation does not tell.
func replyChannel(ctx context.Context, conv *domain.Conversation) domain.Channel {
	if c, ok := ctx.Value(channelKey{}).(domain.Channel); ok {
		return c
	}
	return conv.Channel
}

func (p *ConversationProcessor) hasSessions(req *ProcessRequest) bool {
	return p.history != nil && p.contextStore != nil && req.Channel == domain.ChannelWhatsApp && req.Actor.IsAuthenticated()
}

// activeConversation is the one the thread currently continues.
func (p *ConversationProcessor) activeConversation(ctx context.Context, thread *domain.Conversation, userID string) *domain.Conversation {
	cx, err := p.loadContext(ctx, thread.ID)
	if err != nil || cx.ActiveConversationID == "" {
		return thread
	}
	conv, err := p.convStore.FindByID(ctx, cx.ActiveConversationID)
	if err != nil || conv == nil || conv.CustomerID != userID {
		return thread // deleted on the web, for instance
	}
	return conv
}

// enter continues a conversation from this thread, without the questions it was
// left waiting on.
func (p *ConversationProcessor) enter(ctx context.Context, thread, conv *domain.Conversation) {
	set := func(c *domain.Conversation, change func(*domain.ConversationContext)) {
		cx, err := p.loadContext(ctx, c.ID)
		if err != nil {
			cx = &domain.ConversationContext{Language: c.Language}
		}
		change(cx)
		_ = p.saveContext(ctx, c.ID, cx)
	}
	set(thread, func(cx *domain.ConversationContext) {
		cx.ActiveConversationID = conv.ID
		if conv.ID == thread.ID {
			cx.ActiveConversationID = ""
		}
	})
	set(conv, dropQuestions)
}

func dropQuestions(cx *domain.ConversationContext) {
	cx.MissingParameters, cx.PendingAction, cx.Haggle, cx.SupplierDesk = nil, nil, nil, nil
	cx.ConfirmationState = domain.ConfirmationFlowState{}
}

// session handles what concerns the thread itself. It returns the conversation
// the message belongs to, a reply when the message needs nothing else, and a
// line to put before the answer of a person coming back.
func (p *ConversationProcessor) session(ctx context.Context, thread *domain.Conversation, req *ProcessRequest) (conv *domain.Conversation, reply *ProcessResult, welcomeBack string) {
	conv = p.activeConversation(ctx, thread, req.Actor.ID)
	cx, err := p.loadContext(ctx, conv.ID)
	if err != nil {
		cx = &domain.ConversationContext{Language: conv.Language}
	}
	cx.Language = resolveLanguage(req.Locale, cx.Language)
	first := cx.LastActivityAt == 0
	idle := !first && time.Since(time.Unix(cx.LastActivityAt, 0)) >= idleAfter

	answer := func(c *domain.Conversation, resp *domain.ConversationResponse) (*domain.Conversation, *ProcessResult, string) {
		return c, &ProcessResult{ConversationID: c.ID, Response: resp, RequiresUserInput: true}, ""
	}
	touch := func() { _ = p.saveContext(ctx, conv.ID, cx) }

	text := strings.TrimSpace(req.MessageText)
	command := text
	if typed, ok := typedCmds[strings.ToLower(strings.TrimRight(text, " .!?"))]; ok {
		command = typed
	}
	switch {
	case command == cmdMenu:
		touch()
		return answer(conv, p.welcomeMenu(ctx, conv, cx.Language, !first))
	case command == cmdNew:
		created := domain.NewConversation(domain.ChannelWhatsApp, thread.ExternalID+"#"+domain.NewID(), req.Actor.ID, req.TenantID)
		if err := p.convStore.Create(ctx, created); err != nil {
			p.logger.Warn().Err(err).Msg("New conversation not created")
			return answer(conv, domain.NewConversationResponse(tr(cx.Language, "I couldn't start a new conversation. Try again in a moment.", "Je n’ai pas pu ouvrir une nouvelle conversation. Réessayez dans un instant."), cx.Language))
		}
		p.enter(ctx, thread, created)
		resp := p.welcomeMenu(ctx, created, cx.Language, false)
		resp.Text = tr(cx.Language, "New conversation started.", "Nouvelle conversation ouverte.") + "\n" + resp.Text
		return answer(created, resp)
	case command == cmdConversations:
		touch()
		return answer(conv, p.conversationMenu(ctx, conv, req.Actor.ID, cx.Language))
	case command == cmdContinue:
		dropQuestions(cx)
		touch()
		return answer(conv, domain.NewConversationResponse(tr(cx.Language, "Let's carry on. What do you need?", "On continue. De quoi avez-vous besoin ?"), cx.Language))
	case strings.HasPrefix(command, cmdResume):
		other, err := p.convStore.FindByID(ctx, strings.TrimPrefix(command, cmdResume))
		if err != nil || other == nil || other.CustomerID != req.Actor.ID {
			return answer(conv, domain.NewConversationResponse(tr(cx.Language, "I can't find that conversation.", "Je ne retrouve pas cette conversation."), cx.Language))
		}
		p.enter(ctx, thread, other)
		return answer(other, p.resumed(ctx, other, cx.Language))
	case command == cmdStart+supplierStarter && p.supplierDesk != nil:
		dropQuestions(cx)
		resp := p.supplierBoard(ctx, cx, req.Actor.ID)
		if cx.SupplierDesk != nil {
			cx.SupplierDesk.UpdatedAt = time.Now().Unix()
		}
		touch()
		return answer(conv, resp)
	case command == cmdStart+negotiateStarter && p.negotiator != nil:
		dropQuestions(cx)
		resp := p.negotiationIntro(ctx, cx, req.Actor.ID)
		touch()
		return answer(conv, resp)
	case strings.HasPrefix(command, cmdStart):
		key := strings.TrimPrefix(command, cmdStart)
		for _, s := range starters {
			if s.key == key {
				return answer(conv, p.askStarter(ctx, conv, cx, req, s))
			}
		}
	case (first || idle) && greetingRe.MatchString(text):
		dropQuestions(cx)
		touch()
		return answer(conv, p.welcomeMenu(ctx, conv, cx.Language, !first))
	}
	if idle {
		dropQuestions(cx)
		touch()
		welcomeBack = tr(cx.Language, "Welcome back! Write “menu” to start a new conversation or resume another.",
			"Rebonjour ! Écrivez « menu » pour une nouvelle conversation ou pour en reprendre une autre.")
	}
	return conv, nil, welcomeBack
}

// welcomeMenu is the web's welcome screen: its words, its starting points, and
// the conversations.
func (p *ConversationProcessor) welcomeMenu(ctx context.Context, conv *domain.Conversation, lang string, canContinue bool) *domain.ConversationResponse {
	resp := domain.NewConversationResponse(tr(lang,
		"Hello 👋 What do you want to buy, sell or get done?\nTrezutil helps you find the right suppliers, compare offers, negotiate and complete your business operations.",
		"Bonjour 👋 Que souhaitez-vous acheter, vendre ou faire réaliser ?\nTrezutil vous aide à trouver les bons fournisseurs, comparer les offres, négocier et concrétiser vos opérations commerciales."), lang)
	start := MenuSection{Title: tr(lang, "To begin", "Pour commencer")}
	for _, s := range starters {
		start.Items = append(start.Items, MenuItem{Title: tr(lang, s.titleEN, s.titleFR), Detail: tr(lang, s.detailEN, s.detailFR), Command: cmdStart + s.key})
	}
	if p.negotiator != nil {
		start.Items = append(start.Items, MenuItem{Title: tr(lang, "Negotiate a price", "Négocier un prix"), Detail: tr(lang, "Ask for the best price", "Demander le meilleur prix"), Command: cmdStart + negotiateStarter})
	}
	if p.hasPriceRequests(ctx, conv.CustomerID) {
		start.Items = append(start.Items, MenuItem{Title: tr(lang, "Requests received", "Demandes reçues"), Detail: tr(lang, "Answer your buyers", "Répondre à vos acheteurs"), Command: cmdStart + supplierStarter})
	}
	talks := MenuSection{Title: "Conversations"}
	if title := p.conversationTitle(ctx, conv.ID, ""); canContinue && title != "" {
		talks.Items = append(talks.Items, MenuItem{Title: tr(lang, "Continue", "Continuer"), Detail: title, Command: cmdContinue})
	}
	talks.Items = append(talks.Items,
		MenuItem{Title: tr(lang, "New conversation", "Nouvelle conversation"), Detail: tr(lang, "Start afresh", "Repartir de zéro"), Command: cmdNew},
		MenuItem{Title: tr(lang, "My conversations", "Mes conversations"), Detail: tr(lang, "Resume a past one", "Reprendre une conversation"), Command: cmdConversations})
	resp.Metadata["source"] = "welcome"
	resp.Metadata[MenuKey] = Menu{Button: tr(lang, "Menu", "Voir le menu"), Sections: []MenuSection{start, talks}}
	return resp
}

// conversationMenu lists the person's other conversations, from WhatsApp and the
// web, the latest first.
func (p *ConversationProcessor) conversationMenu(ctx context.Context, current *domain.Conversation, userID, lang string) *domain.ConversationResponse {
	var items []domain.ConversationHistoryItem
	for _, channel := range []domain.Channel{domain.ChannelWhatsApp, domain.ChannelWeb} {
		found, err := p.history.ListByCustomer(ctx, userID, channel, 20)
		if err != nil {
			p.logger.Warn().Err(err).Msg("Conversations not listed")
			continue
		}
		items = append(items, found...)
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].LastActivityAt > items[j].LastActivityAt })

	past := MenuSection{Title: tr(lang, "My conversations", "Mes conversations")}
	for _, item := range items {
		if len(past.Items) == historyShown {
			break
		}
		if item.ID == current.ID || item.Archived {
			continue
		}
		title := item.Title
		if !item.Renamed {
			title = p.conversationTitle(ctx, item.ID, item.Title)
		}
		if title == "" {
			continue // nothing but greetings
		}
		where := "WhatsApp"
		if item.Channel == domain.ChannelWeb {
			where = "Web"
		}
		detail := where + " · " + time.Unix(item.LastActivityAt, 0).In(platformZone).Format("02/01 15:04")
		// A row title is short: a long one is repeated, in full, under it.
		if len([]rune(title)) > 24 {
			detail += " · " + title
		}
		past.Items = append(past.Items, MenuItem{Title: title, Detail: detail, Command: cmdResume + item.ID})
	}
	text := tr(lang, "Choose the conversation to resume.", "Choisissez la conversation à reprendre.")
	if len(past.Items) == 0 {
		text = tr(lang, "You have no other conversation yet.", "Vous n’avez pas encore d’autre conversation.")
	}
	resp := domain.NewConversationResponse(text, lang)
	fresh := MenuSection{Title: tr(lang, "Or", "Ou"), Items: []MenuItem{{Title: tr(lang, "New conversation", "Nouvelle conversation"), Detail: tr(lang, "Start afresh", "Repartir de zéro"), Command: cmdNew}}}
	sections := []MenuSection{fresh}
	if len(past.Items) > 0 {
		sections = []MenuSection{past, fresh}
	}
	resp.Metadata["source"] = "conversations"
	resp.Metadata[MenuKey] = Menu{Button: tr(lang, "Choose", "Choisir"), Sections: sections}
	return resp
}

// conversationTitle is what a conversation is about: the first thing written in
// it that is not a greeting. fallback is used when messages cannot be read.
func (p *ConversationProcessor) conversationTitle(ctx context.Context, id, fallback string) string {
	meaningful := func(s string) bool {
		s = strings.TrimSpace(s)
		return s != "" && !greetingRe.MatchString(s) && !strings.HasPrefix(s, "/") && !isBareYesOrNo(s) && len([]rune(s)) > 2
	}
	if p.messageStore != nil {
		if history, err := p.messageStore.FindByConversationID(ctx, id); err == nil {
			for _, m := range history {
				if m != nil && m.Direction == domain.MessageDirectionInbound && m.Content != nil && meaningful(m.Content.Text) {
					return CleanTitle(m.Content.Text)
				}
			}
			return ""
		}
	}
	if meaningful(fallback) {
		return CleanTitle(fallback)
	}
	return ""
}

// resumed reminds where a conversation stood: the last thing said to the person.
func (p *ConversationProcessor) resumed(ctx context.Context, conv *domain.Conversation, lang string) *domain.ConversationResponse {
	text := tr(lang, "You're back in this conversation.", "Vous reprenez cette conversation.")
	if title := p.conversationTitle(ctx, conv.ID, ""); title != "" {
		text = tr(lang, "You're back in: ", "Vous reprenez : ") + title
	}
	if p.messageStore != nil {
		if history, err := p.messageStore.FindByConversationID(ctx, conv.ID); err == nil {
			for i := len(history) - 1; i >= 0; i-- {
				m := history[i]
				if m == nil || m.Direction != domain.MessageDirectionOutbound || m.Content == nil || strings.TrimSpace(m.Content.Text) == "" {
					continue
				}
				last := []rune(strings.TrimSpace(m.Content.Text))
				if len(last) > 600 {
					last = append(last[:599], '…')
				}
				text += "\n\n" + tr(lang, "Last answer:", "Dernière réponse :") + "\n" + string(last)
				break
			}
		}
	}
	text += "\n\n" + tr(lang, "What do you need?", "De quoi avez-vous besoin ?")
	return domain.NewConversationResponse(text, lang)
}

// askStarter asks what a starting point needs; the answer is searched.
func (p *ConversationProcessor) askStarter(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest, s starter) *domain.ConversationResponse {
	dropQuestions(cx)
	p.awaitSearch(ctx, conv, cx, req)
	resp := domain.NewConversationResponse(tr(cx.Language, s.askEN, s.askFR), cx.Language)
	resp.Metadata["source"] = "clarification_requested"
	resp.Metadata["missing_param"] = "text"
	return resp
}
