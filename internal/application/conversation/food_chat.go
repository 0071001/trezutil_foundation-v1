package conversation

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
)

// Ordering a meal on WhatsApp: "j'ai faim" → share your position → restaurants nearby → the menu with photos → choices
// → cart → delivery or pickup → confirm → pay. One question at a time, answered with a number. Restaurants answer
// their orders with "accepter <ref> <minutes>", "refuser <ref> <motif>" and "prête <ref>".

// FoodDesk is food ordering as the chat uses it.
type FoodDesk interface {
	Nearby(ctx context.Context, q domain.NearbyQuery) ([]food.Card, error)
	Menu(ctx context.Context, storeID string) (*food.Menu, error)
	Quote(ctx context.Context, cart food.Cart) (*food.Quote, error)
	Place(ctx context.Context, customerID string, in food.Checkout) (*domain.FoodOrder, error)
	ForRestaurant(ctx context.Context, actorID, ref string) (*domain.FoodOrder, error)
	Accept(ctx context.Context, actorID, orderID string, prepMinutes int) (*domain.FoodOrder, error)
	Reject(ctx context.Context, actorID, orderID, reason string) (*domain.FoodOrder, error)
	Ready(ctx context.Context, actorID, orderID string) (*domain.FoodOrder, error)
}

// WithFood lets people order meals, and restaurants answer them, in the conversation. phone gives a person's number,
// used as the delivery contact.
func (p *ConversationProcessor) WithFood(desk FoodDesk, phone func(ctx context.Context, userID string) string) *ConversationProcessor {
	p.foodDesk, p.foodPhone = desk, phone
	return p
}

const (
	foodLife        = 45 * time.Minute
	foodPosition    = "position"
	foodRestaurants = "restaurants"
	foodMenu        = "menu"
	foodOptions     = "options"
	foodMode        = "mode"
	foodZone        = "zone"
	foodAddress     = "address"
	foodConfirm     = "confirm"
	maxMenuPhotos   = 6
)

var (
	foodStartRe    = regexp.MustCompile(`(?i)^\s*(?:j['’ ]?ai\s+faim|(?:je\s+(?:veux|voudrais)\s+)?(?:commander\s+(?:à|a)\s+manger|manger|commander\s+un\s+repas)|restaurants?(?:\s+(?:près|pres)\s+de\s+moi)?|(?:commande\s+de\s+)?repas|i(?:'m| am)\s+hungry|order\s+food)\s*[.!]*$`)
	foodStopRe     = regexp.MustCompile(`(?i)^\s*(?:annuler|stop|quitter|cancel)\s*[.!]*$`)
	foodCartRe     = regexp.MustCompile(`(?i)^\s*(?:panier|mon\s+panier|cart)\s*$`)
	foodEmptyRe    = regexp.MustCompile(`(?i)^\s*(?:vider|vider\s+le\s+panier)\s*$`)
	foodCheckoutRe = regexp.MustCompile(`(?i)^\s*(?:commander|valider|terminer|checkout)\s*[.!]*$`)
	foodPickRe     = regexp.MustCompile(`^\s*(\d{1,2})(?:\s*[x×*]\s*(\d{1,2}))?\s*$`)
	foodNumbersRe  = regexp.MustCompile(`^\s*\d{1,2}(?:\s*[,; ]\s*\d{1,2})*\s*$`)
	foodYesRe      = regexp.MustCompile(`(?i)^\s*(?:oui|ok|confirmer|je\s+confirme|yes)\s*[.!]*$`)
	foodLocationRe = regexp.MustCompile(`^@@location\s+(-?\d+(?:\.\d+)?)\s+(-?\d+(?:\.\d+)?)`)
	kitchenRe      = regexp.MustCompile(`(?i)^\s*(accepter|accepte|refuser|refuse|prête|prete|prêt|pret)\s+#?([0-9a-f]{6})(?:\s+(.*))?$`)
)

func (p *ConversationProcessor) foodReply(cx *domain.ConversationContext, text string, choices ...string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "food"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return &ProcessResult{Response: resp, RequiresUserInput: true}
}

func foodMoney(minor int64, currency string) string {
	if minor%100 == 0 {
		return fmt.Sprintf("%d %s", minor/100, currency)
	}
	return fmt.Sprintf("%d,%02d %s", minor/100, minor%100, currency)
}

// foodChat handles the messages of a meal being ordered, and the restaurant's answers. handled is false for the rest.
func (p *ConversationProcessor) foodChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.foodDesk == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(req.MessageText)
	answer := func(r *ProcessResult) (*ProcessResult, bool) {
		r.ConversationID = conv.ID
		_ = p.saveContext(ctx, conv.ID, cx)
		return r, true
	}
	if m := kitchenRe.FindStringSubmatch(text); m != nil {
		return answer(p.kitchenCommand(ctx, cx, req.Actor.ID, strings.ToLower(m[1]), m[2], strings.TrimSpace(m[3])))
	}
	if f := cx.Food; f != nil && time.Since(time.Unix(f.UpdatedAt, 0)) > foodLife {
		cx.Food = nil
	}
	if foodStartRe.MatchString(text) {
		cx.Food = &domain.ChatFood{Step: foodPosition, UpdatedAt: time.Now().Unix()}
		return answer(p.foodReply(cx, tr(cx.Language,
			"Let’s find you something to eat. Send me your location (📎 → Location): I only use it to find restaurants near you.",
			"Trouvons à manger ! Envoyez-moi votre position (📎 → Position) : je l’utilise seulement pour chercher les restaurants près de vous.")))
	}
	f := cx.Food
	if f == nil {
		return nil, false
	}
	if foodStopRe.MatchString(text) {
		cx.Food = nil
		return answer(p.foodReply(cx, tr(cx.Language, "Alright, nothing was ordered.", "D’accord, rien n’a été commandé.")))
	}
	f.UpdatedAt = time.Now().Unix()
	var r *ProcessResult
	switch f.Step {
	case foodPosition:
		m := foodLocationRe.FindStringSubmatch(text)
		if m == nil {
			return nil, false
		}
		f.Latitude, _ = strconv.ParseFloat(m[1], 64)
		f.Longitude, _ = strconv.ParseFloat(m[2], 64)
		r = p.foodNearby(ctx, cx)
	case foodRestaurants:
		r = p.foodChooseRestaurant(ctx, cx, text)
	case foodMenu:
		r = p.foodFromMenu(ctx, cx, text)
	case foodOptions:
		r = p.foodChooseOption(ctx, cx, text)
	case foodMode:
		r = p.foodChooseMode(ctx, cx, text)
	case foodZone:
		r = p.foodChooseZone(cx, text)
	case foodAddress:
		if strings.HasPrefix(text, "@@") || len([]rune(text)) < 5 || strings.HasSuffix(text, "?") {
			return nil, false
		}
		f.Address = text
		r = p.foodSummary(ctx, cx)
	case foodConfirm:
		if !foodYesRe.MatchString(text) {
			return nil, false
		}
		r = p.foodPlace(ctx, cx, req.Actor.ID)
	}
	if r == nil {
		return nil, false // something else: the meal being ordered waits
	}
	return answer(r)
}

func (p *ConversationProcessor) foodNearby(ctx context.Context, cx *domain.ConversationContext) *ProcessResult {
	f := cx.Food
	cards, err := p.foodDesk.Nearby(ctx, domain.NearbyQuery{Latitude: f.Latitude, Longitude: f.Longitude, RadiusKm: 8, Limit: 8})
	if err != nil {
		return p.foodReply(cx, tr(cx.Language, "I could not search right now. Send your location again in a moment.", "Je n’ai pas pu chercher. Renvoyez votre position dans un instant."))
	}
	if len(cards) == 0 {
		cx.Food = nil
		return p.foodReply(cx, tr(cx.Language, "No restaurant near you on Trezutil yet.", "Aucun restaurant Trezutil près de vous pour le moment."))
	}
	f.Step, f.Stores = foodRestaurants, nil
	var b strings.Builder
	b.WriteString(tr(cx.Language, "Near you:\n", "Près de vous :\n"))
	for i, c := range cards {
		f.Stores = append(f.Stores, c.Restaurant.StoreID)
		state := tr(cx.Language, "open", "ouvert")
		if c.State != domain.OrderableNow {
			state = tr(cx.Language, "closed", "fermé")
		}
		fmt.Fprintf(&b, "%d. %s — %.1f km — %s\n", i+1, c.Restaurant.Name, c.Km, state)
	}
	b.WriteString(tr(cx.Language, "Which one? Send its number.", "Lequel ? Envoyez son numéro."))
	return p.foodReply(cx, b.String())
}

func (p *ConversationProcessor) foodChooseRestaurant(ctx context.Context, cx *domain.ConversationContext, text string) *ProcessResult {
	f := cx.Food
	m := foodPickRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	i, _ := strconv.Atoi(m[1])
	if i < 1 || i > len(f.Stores) {
		return p.foodReply(cx, tr(cx.Language, "Send one of the numbers of the list.", "Envoyez un des numéros de la liste."))
	}
	f.StoreID, f.Lines = f.Stores[i-1], nil
	return p.foodShowMenu(ctx, cx, "")
}

// foodShowMenu lists the orderable dishes by section, numbered, with the photos of the first ones.
func (p *ConversationProcessor) foodShowMenu(ctx context.Context, cx *domain.ConversationContext, intro string) *ProcessResult {
	f := cx.Food
	menu, err := p.foodDesk.Menu(ctx, f.StoreID)
	if err != nil {
		return p.foodReply(cx, tr(cx.Language, "I could not open that menu.", "Je n’ai pas pu ouvrir ce menu."))
	}
	if menu.Card.State != domain.OrderableNow {
		f.Step = foodRestaurants
		return p.foodReply(cx, fmt.Sprintf(tr(cx.Language, "%s is not taking orders right now. Choose another number.", "%s ne prend pas de commandes en ce moment. Choisissez un autre numéro."), menu.Card.Restaurant.Name))
	}
	f.Step, f.Name, f.Dishes = foodMenu, menu.Card.Restaurant.Name, nil
	var b strings.Builder
	if intro != "" {
		b.WriteString(intro + "\n\n")
	}
	fmt.Fprintf(&b, "🍽️ %s\n", f.Name)
	var photos []map[string]string
	sections := append(append([]domain.MenuSection{}, menu.Sections...), domain.MenuSection{ID: "", Name: tr(cx.Language, "Other", "Autres")})
	known := map[string]bool{}
	for _, s := range menu.Sections {
		known[s.ID] = true
	}
	for _, s := range sections {
		titled := false
		for _, d := range menu.Dishes {
			in := d.SectionID == s.ID || (s.ID == "" && !known[d.SectionID])
			if !in || !d.Orderable() {
				continue
			}
			if !titled {
				if len(menu.Sections) > 0 {
					fmt.Fprintf(&b, "\n*%s*\n", s.Name)
				}
				titled = true
			}
			f.Dishes = append(f.Dishes, d.ListingID)
			line := fmt.Sprintf("%d. %s — %s", len(f.Dishes), d.Title, foodMoney(d.PriceMinor, d.Currency))
			b.WriteString(line + "\n")
			if d.ImageURL != "" && len(photos) < maxMenuPhotos {
				photos = append(photos, map[string]string{"url": d.ImageURL, "caption": line})
			}
		}
	}
	if len(f.Dishes) == 0 {
		f.Step = foodRestaurants
		return p.foodReply(cx, tr(cx.Language, "Nothing is available there right now. Choose another number.", "Rien n’est disponible là pour le moment. Choisissez un autre numéro."))
	}
	b.WriteString(tr(cx.Language, "\nSend a number to add a dish (“2x3” for three of dish 2).", "\nEnvoyez un numéro pour ajouter un plat (« 2x3 » pour trois du plat 2)."))
	r := p.foodReply(cx, b.String())
	if len(photos) > 0 {
		r.Response.Metadata["photos"] = photos
	}
	return r
}

func (p *ConversationProcessor) foodFromMenu(ctx context.Context, cx *domain.ConversationContext, text string) *ProcessResult {
	f := cx.Food
	switch {
	case foodCartRe.MatchString(text):
		return p.foodCart(ctx, cx, "")
	case foodEmptyRe.MatchString(text):
		f.Lines = nil
		return p.foodReply(cx, tr(cx.Language, "Your cart is empty.", "Votre panier est vide."))
	case strings.EqualFold(text, "menu"):
		return p.foodShowMenu(ctx, cx, "")
	case foodCheckoutRe.MatchString(text):
		if len(f.Lines) == 0 {
			return p.foodReply(cx, tr(cx.Language, "Your cart is empty: send a dish number first.", "Votre panier est vide : envoyez d’abord le numéro d’un plat."))
		}
		return p.foodAskMode(ctx, cx)
	}
	m := foodPickRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	i, _ := strconv.Atoi(m[1])
	if i < 1 || i > len(f.Dishes) {
		return p.foodReply(cx, tr(cx.Language, "That number is not on the menu.", "Ce numéro n’est pas au menu."))
	}
	qty := 1
	if m[2] != "" {
		qty, _ = strconv.Atoi(m[2])
	}
	if qty < 1 || qty > food.MaxLineQuantity || len(f.Lines) >= food.MaxCartLines {
		return p.foodReply(cx, tr(cx.Language, "At most 20 of a dish.", "Au maximum 20 par plat."))
	}
	f.Picking, f.Group = &domain.ChatFoodLine{ListingID: f.Dishes[i-1], Quantity: qty}, 0
	return p.foodNextChoice(ctx, cx)
}

func (p *ConversationProcessor) pickingDish(ctx context.Context, f *domain.ChatFood) *domain.Dish {
	menu, err := p.foodDesk.Menu(ctx, f.StoreID)
	if err != nil || f.Picking == nil {
		return nil
	}
	for i := range menu.Dishes {
		if menu.Dishes[i].ListingID == f.Picking.ListingID && menu.Dishes[i].Orderable() {
			return &menu.Dishes[i]
		}
	}
	return nil
}

func availableOptions(g domain.OptionGroup) []domain.Option {
	var out []domain.Option
	for _, o := range g.Options {
		if o.Available {
			out = append(out, o)
		}
	}
	return out
}

// foodNextChoice asks the next choice of the dish being added, or puts it in the cart.
func (p *ConversationProcessor) foodNextChoice(ctx context.Context, cx *domain.ConversationContext) *ProcessResult {
	f := cx.Food
	d := p.pickingDish(ctx, f)
	if d == nil {
		f.Step, f.Picking = foodMenu, nil
		return p.foodReply(cx, tr(cx.Language, "That dish is no longer available.", "Ce plat n’est plus disponible."))
	}
	f.Picking.Title = d.Title
	if f.Group < len(d.Groups) {
		g := d.Groups[f.Group]
		f.Step = foodOptions
		var b strings.Builder
		fmt.Fprintf(&b, "%s — %s :\n", d.Title, g.Name)
		for i, o := range availableOptions(g) {
			fmt.Fprintf(&b, "%d. %s", i+1, o.Name)
			if o.PriceDeltaMinor > 0 {
				fmt.Fprintf(&b, " (+%s)", foodMoney(o.PriceDeltaMinor, d.Currency))
			}
			b.WriteString("\n")
		}
		if g.Max > 1 {
			fmt.Fprintf(&b, tr(cx.Language, "Up to %d, e.g. “1,2”.", "Jusqu’à %d, par exemple « 1,2 »."), g.Max)
		} else {
			b.WriteString(tr(cx.Language, "Send a number.", "Envoyez un numéro."))
		}
		if g.Min == 0 {
			b.WriteString(tr(cx.Language, " “0” for none.", " « 0 » pour aucun."))
		}
		return p.foodReply(cx, b.String())
	}
	f.Lines = append(f.Lines, *f.Picking)
	added := fmt.Sprintf(tr(cx.Language, "Added: %d × %s.", "Ajouté : %d × %s."), f.Picking.Quantity, f.Picking.Title)
	f.Picking, f.Step = nil, foodMenu
	return p.foodCart(ctx, cx, added)
}

func (p *ConversationProcessor) foodChooseOption(ctx context.Context, cx *domain.ConversationContext, text string) *ProcessResult {
	f := cx.Food
	if !foodNumbersRe.MatchString(text) {
		return nil
	}
	d := p.pickingDish(ctx, f)
	if d == nil || f.Group >= len(d.Groups) {
		return p.foodNextChoice(ctx, cx)
	}
	g := d.Groups[f.Group]
	options := availableOptions(g)
	var ids []string
	for _, part := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		n, _ := strconv.Atoi(part)
		if n == 0 && g.Min == 0 {
			continue
		}
		if n < 1 || n > len(options) {
			return p.foodReply(cx, tr(cx.Language, "Send one of the numbers shown.", "Envoyez un des numéros affichés."))
		}
		ids = append(ids, options[n-1].ID)
	}
	if len(ids) < g.Min || len(ids) > g.Max {
		return p.foodReply(cx, fmt.Sprintf(tr(cx.Language, "Choose between %d and %d.", "Choisissez entre %d et %d."), g.Min, g.Max))
	}
	if len(ids) > 0 {
		f.Picking.Choices = append(f.Picking.Choices, domain.OptionChoice{GroupID: g.ID, OptionIDs: ids})
	}
	f.Group++
	return p.foodNextChoice(ctx, cx)
}

func cartOf(f *domain.ChatFood, mode, zone string) food.Cart {
	cart := food.Cart{StoreID: f.StoreID, Mode: mode, ZoneID: zone}
	for _, l := range f.Lines {
		cart.Lines = append(cart.Lines, food.CartLine{ListingID: l.ListingID, Quantity: l.Quantity, Choices: l.Choices})
	}
	return cart
}

// quoted prices the cart as the server sees it now; pickup first (it needs no zone), delivery if pickup is refused.
func (p *ConversationProcessor) quoted(ctx context.Context, f *domain.ChatFood) (*food.Quote, error) {
	q, err := p.foodDesk.Quote(ctx, cartOf(f, domain.FoodPickup, ""))
	if errors.Is(err, domain.ErrFoodNotOrderable) {
		if d, derr := p.foodDesk.Quote(ctx, cartOf(f, domain.FoodDelivery, "")); derr == nil {
			return d, nil
		}
	}
	return q, err
}

func quoteLines(b *strings.Builder, q *food.Quote) {
	for _, l := range q.Lines {
		var names []string
		for _, o := range l.Options {
			names = append(names, o.Name)
		}
		fmt.Fprintf(b, "• %d × %s", l.Quantity, l.Title)
		if len(names) > 0 {
			fmt.Fprintf(b, " (%s)", strings.Join(names, ", "))
		}
		fmt.Fprintf(b, " — %s\n", foodMoney(l.LineMinor, q.Currency))
	}
}

func refusal(cx *domain.ConversationContext, err error) string {
	why := strings.TrimPrefix(err.Error(), domain.ErrFoodNotOrderable.Error()+": ")
	return tr(cx.Language, "Not possible: ", "Impossible : ") + why
}

func (p *ConversationProcessor) foodCart(ctx context.Context, cx *domain.ConversationContext, intro string) *ProcessResult {
	f := cx.Food
	if len(f.Lines) == 0 {
		return p.foodReply(cx, tr(cx.Language, "Your cart is empty.", "Votre panier est vide."))
	}
	var b strings.Builder
	if intro != "" {
		b.WriteString(intro + "\n\n")
	}
	q, err := p.quoted(ctx, f)
	if err != nil {
		// Under the minimum, closed, sold out: say so and keep the cart.
		b.WriteString(refusal(cx, err) + "\n")
	} else {
		b.WriteString(tr(cx.Language, "Your cart:\n", "Votre panier :\n"))
		quoteLines(&b, q)
		fmt.Fprintf(&b, tr(cx.Language, "Dishes: %s\n", "Plats : %s\n"), foodMoney(q.SubtotalMinor, q.Currency))
	}
	b.WriteString(tr(cx.Language, "Another number to add more, “commander” to finish, “vider” to start over.",
		"Un autre numéro pour ajouter, « commander » pour finir, « vider » pour recommencer."))
	return p.foodReply(cx, b.String(), "commander", "menu")
}

func (p *ConversationProcessor) foodAskMode(ctx context.Context, cx *domain.ConversationContext) *ProcessResult {
	f := cx.Food
	q, err := p.quoted(ctx, f)
	if err != nil {
		return p.foodReply(cx, refusal(cx, err))
	}
	delivers, pickup := len(q.Zones) > 0, q.Restaurant.PickupAllowed
	switch {
	case delivers && pickup:
		f.Step = foodMode
		return p.foodReply(cx, tr(cx.Language, "1. Delivery\n2. I pick it up", "1. Livraison\n2. Je viens la chercher"), "1", "2")
	case delivers:
		return p.foodAskZone(cx, q)
	case pickup:
		f.Mode = domain.FoodPickup
		return p.foodSummary(ctx, cx)
	}
	return p.foodReply(cx, tr(cx.Language, "This restaurant cannot deliver yet.", "Ce restaurant ne peut pas encore livrer."))
}

func (p *ConversationProcessor) foodChooseMode(ctx context.Context, cx *domain.ConversationContext, text string) *ProcessResult {
	switch t := strings.ToLower(text); {
	case t == "1" || strings.HasPrefix(t, "livr"):
		q, err := p.quoted(ctx, cx.Food)
		if err != nil {
			return p.foodReply(cx, refusal(cx, err))
		}
		return p.foodAskZone(cx, q)
	case t == "2" || strings.Contains(t, "chercher") || strings.Contains(t, "emporter"):
		cx.Food.Mode = domain.FoodPickup
		return p.foodSummary(ctx, cx)
	}
	return nil
}

func (p *ConversationProcessor) foodAskZone(cx *domain.ConversationContext, q *food.Quote) *ProcessResult {
	f := cx.Food
	f.Mode, f.Step, f.Zones = domain.FoodDelivery, foodZone, nil
	var b strings.Builder
	b.WriteString(tr(cx.Language, "Which district?\n", "Dans quelle commune ?\n"))
	for i, z := range q.Zones {
		f.Zones = append(f.Zones, z.ID)
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, z.Name, foodMoney(z.FeeMinor, z.Currency))
	}
	return p.foodReply(cx, strings.TrimSpace(b.String()))
}

func (p *ConversationProcessor) foodChooseZone(cx *domain.ConversationContext, text string) *ProcessResult {
	f := cx.Food
	m := foodPickRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	i, _ := strconv.Atoi(m[1])
	if i < 1 || i > len(f.Zones) {
		return p.foodReply(cx, tr(cx.Language, "Send one of the numbers of the list.", "Envoyez un des numéros de la liste."))
	}
	f.ZoneID, f.Step = f.Zones[i-1], foodAddress
	return p.foodReply(cx, tr(cx.Language, "Your address, with a landmark (e.g. “12 Commerce Avenue, next to the pharmacy”).",
		"Votre adresse, avec un repère (par exemple « avenue du Commerce 12, à côté de la pharmacie »)."))
}

func (p *ConversationProcessor) foodSummary(ctx context.Context, cx *domain.ConversationContext) *ProcessResult {
	f := cx.Food
	q, err := p.foodDesk.Quote(ctx, cartOf(f, f.Mode, f.ZoneID))
	if err != nil {
		f.Step = foodMenu
		return p.foodReply(cx, refusal(cx, err))
	}
	f.Step, f.Key = foodConfirm, domain.NewID()
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", f.Name)
	quoteLines(&b, q)
	if f.Mode == domain.FoodDelivery {
		fmt.Fprintf(&b, tr(cx.Language, "Delivery: %s\nTo: %s\n", "Livraison : %s\nÀ : %s\n"), foodMoney(q.FeeMinor, q.Currency), f.Address)
	} else {
		b.WriteString(tr(cx.Language, "Pickup at the restaurant\n", "À récupérer au restaurant\n"))
	}
	fmt.Fprintf(&b, tr(cx.Language, "*Total: %s* (ready in about %d min)\n", "*Total : %s* (prêt en %d min environ)\n"), foodMoney(q.TotalMinor, q.Currency), q.PrepMinutes)
	b.WriteString(tr(cx.Language, "Reply “oui” to order, “annuler” to stop.", "Répondez « oui » pour commander, « annuler » pour arrêter."))
	return p.foodReply(cx, b.String(), "oui", "annuler")
}

func (p *ConversationProcessor) foodPlace(ctx context.Context, cx *domain.ConversationContext, userID string) *ProcessResult {
	f := cx.Food
	phone := ""
	if p.foodPhone != nil {
		phone = p.foodPhone(ctx, userID)
	}
	order, err := p.foodDesk.Place(ctx, userID, food.Checkout{Cart: cartOf(f, f.Mode, f.ZoneID), Address: f.Address, ReceiverPhone: phone, IdempotencyKey: "wa:" + f.Key})
	if err != nil {
		f.Step = foodMenu
		return p.foodReply(cx, refusal(cx, err))
	}
	cx.Food = nil
	link := ""
	if p.webURL != "" {
		link = "\n" + p.webURL + "/purchases/" + order.OrderID
	}
	return p.foodReply(cx, fmt.Sprintf(tr(cx.Language,
		"Order %s ready for payment: %s.\nPay here to send it to the restaurant:%s\nI will tell you here when it is accepted.",
		"Commande %s prête à payer : %s.\nPayez ici pour l’envoyer au restaurant :%s\nJe vous préviens ici dès qu’elle est acceptée."),
		food.Ref(order.OrderID), foodMoney(order.TotalMinor, order.Currency), link))
}

// kitchenCommand is a restaurant answering from WhatsApp.
func (p *ConversationProcessor) kitchenCommand(ctx context.Context, cx *domain.ConversationContext, actorID, verb, ref, rest string) *ProcessResult {
	order, err := p.foodDesk.ForRestaurant(ctx, actorID, ref)
	if err != nil {
		return p.foodReply(cx, fmt.Sprintf(tr(cx.Language, "No open order %s for your restaurant.", "Aucune commande %s en cours pour votre restaurant."), strings.ToUpper(ref)))
	}
	var done string
	switch {
	case strings.HasPrefix(verb, "accept"):
		minutes, convErr := strconv.Atoi(strings.Fields(rest + " 0")[0])
		if convErr != nil || minutes < 1 {
			return p.foodReply(cx, fmt.Sprintf(tr(cx.Language, "In how many minutes? Write “accepter %s 20”.", "Dans combien de minutes ? Écrivez « accepter %s 20 »."), strings.ToUpper(ref)))
		}
		_, err = p.foodDesk.Accept(ctx, actorID, order.OrderID, minutes)
		done = fmt.Sprintf(tr(cx.Language, "Accepted. When it is ready, write “prête %s”.", "Acceptée. Quand elle est prête, écrivez « prête %s »."), strings.ToUpper(ref))
	case strings.HasPrefix(verb, "refus"):
		if rest == "" {
			return p.foodReply(cx, fmt.Sprintf(tr(cx.Language, "Why? Write “refuser %s reason”.", "Pourquoi ? Écrivez « refuser %s motif »."), strings.ToUpper(ref)))
		}
		_, err = p.foodDesk.Reject(ctx, actorID, order.OrderID, rest)
		done = tr(cx.Language, "Refused. The customer is told and refunded.", "Refusée. Le client est prévenu et remboursé.")
	default:
		var ready *domain.FoodOrder
		ready, err = p.foodDesk.Ready(ctx, actorID, order.OrderID)
		done = tr(cx.Language, "Marked ready.", "Marquée prête.")
		if err == nil && ready.Mode == domain.FoodDelivery {
			done += tr(cx.Language, " A courier is being called.", " Un livreur est appelé.")
		}
	}
	if err != nil {
		return p.foodReply(cx, tr(cx.Language, "That order is no longer in that state.", "Cette commande n’est plus dans cet état."))
	}
	return p.foodReply(cx, done)
}
