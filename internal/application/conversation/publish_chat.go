package conversation

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/domain"
)

// Publishing an offer from WhatsApp. A seller sends a photo and a few lines ("Ciment Lafarge 50 kg, 12 $, stock 40");
// Trezutil reads them into a structured offer (title, description, price and currency, stock, whether it is a service,
// the category), says what it understood and what is missing, and publishes after one yes. A photo alone, then the
// details, or the details then the photos: any order. Nothing goes on sale before the yes.

// PublishDesk is the publishing service as the chat uses it.
type PublishDesk interface {
	Target(ctx context.Context, userID string) (*publishing.Target, error)
	GuessCategory(ctx context.Context, title, description string) (*domain.Category, error)
	Categories(ctx context.Context) ([]domain.Category, error)
	Publish(ctx context.Context, userID string, t *publishing.Target, d publishing.Draft) (*domain.Listing, error)
}

// WithPublishing lets sellers publish offers from WhatsApp.
func (p *ConversationProcessor) WithPublishing(desk PublishDesk) *ConversationProcessor {
	p.publishDesk = desk
	return p
}

// PhotoPrefix starts the text a photo received on WhatsApp is turned into: "@@photo <address> <caption>".
const PhotoPrefix = "@@photo "

const (
	publishLife     = 60 * time.Minute
	maxPublishPhoto = 6
	pubCollect      = "collect"
	pubCategory     = "category"
	pubConfirm      = "confirm"
)

var (
	startPublishRe = regexp.MustCompile(`(?i)^\s*(?:je\s+(?:veux|voudrais|souhaite)\s+)?(?:publier|vendre|poster|mettre\s+en\s+vente|ajouter)(?:\s+(?:un|une|mon|ma|des|ce|cet|cette)?\s*(?:nouveau|nouvelle)?\s*(?:produit|annonce|offre|service|article|photo))?\s*[.!]*$`)
	photoMsgRe     = regexp.MustCompile(`(?s)^@@photo\s+(\S+)(?:\s+(.*))?$`)
	cancelPubRe    = regexp.MustCompile(`(?i)^\s*(?:annuler|abandonner|laisse[rz]?\s+tomber|cancel|stop)\s*[.!]*$`)
	confirmPubRe   = regexp.MustCompile(`(?i)^\s*(?:(?:oui|ok|yes|d'accord|c'est\s+bon|valide[rz]?)(?:\s*,?\s*publi\w*)?|publi\w*)\s*[.!]*$`)
	editPubRe      = regexp.MustCompile(`(?i)^\s*(?:modifier|corriger|changer|edit|change)\s*[.!]*$`)
	titleLineRe    = regexp.MustCompile(`(?is)^\s*titre\s*:?\s*(.+)$`)
	descLineRe     = regexp.MustCompile(`(?is)^\s*description\s*:?\s*(.+)$`)
	dollarsRe      = regexp.MustCompile(`(?i)^\s*(?:en\s+)?(?:dollars?|usd|us\s*\$|\$)\s*[.!]*$`)
	francsRe       = regexp.MustCompile(`(?i)^\s*(?:en\s+)?(?:francs?(?:\s+congolais)?|fc|cdf)\s*[.!]*$`)
	bareNumberRe   = regexp.MustCompile(`^\s*(\d{1,3}(?:[ .]\d{3})+|\d+)(?:[.,](\d{1,2}))?\s*$`)
)

func (p *ConversationProcessor) publishReply(cx *domain.ConversationContext, text string, choices ...string) *ProcessResult {
	resp := domain.NewConversationResponse(text, cx.Language)
	resp.Metadata["source"] = "publishing"
	if len(choices) > 0 {
		resp.Metadata["suggestions"] = choices
	}
	return &ProcessResult{Response: resp, RequiresUserInput: true}
}

// publishChat reads the messages of a seller preparing an offer. handled is false for everything else.
func (p *ConversationProcessor) publishChat(ctx context.Context, conv *domain.Conversation, cx *domain.ConversationContext, req *ProcessRequest) (*ProcessResult, bool) {
	if p.publishDesk == nil || replyChannel(ctx, conv) != domain.ChannelWhatsApp || !req.Actor.IsAuthenticated() {
		return nil, false
	}
	text := strings.TrimSpace(req.MessageText)
	userID := req.Actor.ID
	answer := func(r *ProcessResult) (*ProcessResult, bool) {
		r.ConversationID = conv.ID
		_ = p.saveContext(ctx, conv.ID, cx)
		return r, true
	}

	if d := cx.Publishing; d != nil && time.Since(time.Unix(d.UpdatedAt, 0)) > publishLife {
		cx.Publishing = nil
	}

	photo := photoMsgRe.FindStringSubmatch(text)
	starting := startPublishRe.MatchString(text)
	if cx.Publishing == nil && photo == nil && !starting {
		return nil, false
	}
	// A search or a question passes on to the normal pipeline once the context is saved.
	pass := func() (*ProcessResult, bool) {
		_ = p.saveContext(ctx, conv.ID, cx)
		return nil, false
	}
	switch d := cx.Publishing; {
	case d == nil && photo != nil:
		// A first photo: sell it, find it, or ask which.
		caption := strings.TrimSpace(photo[2])
		switch sells, seeks := photoAsks(caption); {
		case seeks:
			if r, handled := p.searchByPhoto(ctx, cx, req, photo[1], caption); handled {
				return answer(r)
			}
			return pass()
		case !sells:
			cx.Publishing = &domain.ChatPublishing{Step: pubChoose, Photos: []string{photo[1]}, Title: caption, UpdatedAt: nowUnix()}
			return answer(p.askPhotoPurpose(cx))
		}
	case d != nil && d.Step == pubChoose && photo == nil:
		switch {
		case cancelPubRe.MatchString(text):
			cx.Publishing = nil
			return answer(p.publishReply(cx, tr(cx.Language, "Alright, I will forget this photo.", "D’accord, j’oublie cette photo.")))
		case chooseSearchRe.MatchString(text):
			if r, handled := p.searchByPhoto(ctx, cx, req, firstPhoto(d), d.Title); handled {
				return answer(r)
			}
			return pass()
		case choosePublishRe.MatchString(text):
			// Sell it: check the business now, then carry on with the photo and whatever the caption said.
			target, err := p.publishDesk.Target(ctx, userID)
			if err != nil {
				cx.Publishing = nil
				return answer(p.publishReply(cx, p.publishNoShop(cx, err)))
			}
			caption := d.Title
			d.Step, d.Title, d.UpdatedAt = pubCollect, "", nowUnix()
			if caption != "" {
				p.mergeText(d, caption)
			}
			return answer(p.publishProgress(ctx, cx, target))
		case p.publishWants(&domain.ChatPublishing{Step: pubCollect}, text):
			// Details typed straight away ("Ciment 12 $"): they mean "sell it".
		default:
			return nil, false // something else: the photo waits
		}
		d.Step = pubCollect
	case d != nil && d.Step == pubDescribe && photo == nil:
		if cancelPubRe.MatchString(text) {
			cx.Publishing = nil
			return answer(p.publishReply(cx, tr(cx.Language, "Alright.", "D’accord.")))
		}
		cx.Publishing = nil
		if words := searchWords(text); words != "" && !strings.HasSuffix(text, "?") {
			req.MessageText = tr(cx.Language, "I am looking for ", "je cherche ") + words
		}
		return pass()
	}
	if cx.Publishing != nil && photo == nil && !starting && !p.publishWants(cx.Publishing, text) {
		return nil, false // something else: the draft waits, nothing is lost
	}

	target, err := p.publishDesk.Target(ctx, userID)
	if err != nil {
		cx.Publishing = nil
		return answer(p.publishReply(cx, p.publishNoShop(cx, err)))
	}
	if cx.Publishing == nil {
		cx.Publishing = &domain.ChatPublishing{Step: pubCollect}
	}
	d := cx.Publishing
	d.UpdatedAt = time.Now().Unix()

	switch {
	case cancelPubRe.MatchString(text):
		cx.Publishing = nil
		return answer(p.publishReply(cx, tr(cx.Language, "Alright, nothing was published.", "D’accord, rien n’a été publié.")))
	case starting && photo == nil:
		return answer(p.publishReply(cx, tr(cx.Language,
			"Send me a photo of what you sell, with a few lines: name, price, details. For example: “Lafarge cement 50 kg, 12 $, stock 40”.",
			"Envoyez-moi une photo de ce que vous vendez, avec quelques lignes : nom, prix, détails. Par exemple : « Ciment Lafarge 50 kg, 12 $, stock 40 ».")))
	case photo != nil:
		if len(d.Photos) < maxPublishPhoto {
			d.Photos = append(d.Photos, photo[1])
		}
		// "à vendre" says what to do, not what the thing is: it is not its name.
		text = strings.TrimSpace(captionSellsRe.ReplaceAllString(photo[2], " "))
	case editPubRe.MatchString(text):
		d.Step = pubCollect
		return answer(p.publishReply(cx, tr(cx.Language, "What changes? Write it: “price 45 $”, “title: …”, “description: …”, or send another photo.",
			"Qu’est-ce qui change ? Écrivez-le : « prix 45 $ », « titre : … », « description : … », ou envoyez une autre photo.")))
	case d.Step == pubConfirm && confirmPubRe.MatchString(text):
		return answer(p.publishNow(ctx, cx, userID, target))
	}

	if d.Step == pubCategory {
		if c := p.pickCategory(ctx, d, text); c != nil {
			d.CategoryID, d.CategoryName, d.Step, d.Choices = c.ID, c.Name, pubCollect, nil
			text = ""
		} else if text != "" {
			return answer(p.askCategory(ctx, cx))
		}
	}
	if text != "" {
		p.mergeText(d, text)
	}
	return answer(p.publishProgress(ctx, cx, target))
}

// publishWants says whether a message belongs to the offer being prepared.
func (p *ConversationProcessor) publishWants(d *domain.ChatPublishing, text string) bool {
	switch {
	case cancelPubRe.MatchString(text), editPubRe.MatchString(text), titleLineRe.MatchString(text), descLineRe.MatchString(text):
		return true
	case d.Step == pubConfirm && confirmPubRe.MatchString(text):
		return true
	case d.Step == pubCategory:
		return true
	case d.Price > 0 && d.Currency == "" && (dollarsRe.MatchString(text) || francsRe.MatchString(text)):
		return true
	case d.Price == 0 && bareNumberRe.MatchString(text):
		return true
	}
	f := publishing.Parse(text)
	return f.Price > 0 || f.Quantity > 0 || (d.Title == "" && f.Title != "" && len(strings.Fields(text)) <= 40 && !strings.HasSuffix(strings.TrimSpace(text), "?"))
}

func firstPhoto(d *domain.ChatPublishing) string {
	if len(d.Photos) == 0 {
		return ""
	}
	return d.Photos[0]
}

func nowUnix() int64 { return time.Now().Unix() }

func (p *ConversationProcessor) mergeText(d *domain.ChatPublishing, text string) {
	if m := titleLineRe.FindStringSubmatch(text); m != nil {
		d.Title = strings.TrimSpace(m[1])
		return
	}
	if m := descLineRe.FindStringSubmatch(text); m != nil {
		d.Description = strings.TrimSpace(m[1])
		return
	}
	switch {
	case d.Price > 0 && d.Currency == "" && dollarsRe.MatchString(text):
		d.Currency = "USD"
		return
	case d.Price > 0 && d.Currency == "" && francsRe.MatchString(text):
		d.Currency = "CDF"
		return
	}
	if m := bareNumberRe.FindStringSubmatch(text); m != nil && d.Price == 0 {
		digits := strings.NewReplacer(" ", "", ".", "").Replace(m[1])
		if v, err := strconv.ParseFloat(digits, 64); err == nil {
			if m[2] != "" {
				c, _ := strconv.ParseFloat("0."+m[2], 64)
				v += c
			}
			d.Price = v
			return
		}
	}
	f := publishing.Fields{Title: d.Title, Description: d.Description, Price: d.Price, Currency: d.Currency, Service: d.Service, Negotiable: d.Negotiable, Quantity: d.Quantity}.Merge(publishing.Parse(text))
	d.Title, d.Description, d.Price, d.Currency, d.Service, d.Negotiable, d.Quantity = f.Title, f.Description, f.Price, f.Currency, f.Service, f.Negotiable, f.Quantity
}

func (p *ConversationProcessor) publishNoShop(cx *domain.ConversationContext, err error) string {
	if p.signupDesk != nil { // registration happens here, no need to leave the chat
		if err == publishing.ErrNoShop {
			return tr(cx.Language, "Your business has no shop yet: write “créer ma boutique”, then send your photo again.", "Votre entreprise n’a pas encore de boutique : écrivez « créer ma boutique », puis renvoyez votre photo.")
		}
		if err == publishing.ErrNotSupplier {
			return tr(cx.Language, "To publish offers, register your business here: write “devenir fournisseur”.", "Pour publier des offres, inscrivez votre entreprise ici même : écrivez « devenir fournisseur ».")
		}
	}
	link := ""
	if p.webURL != "" {
		link = " " + p.webURL + "/supplier"
	}
	if err == publishing.ErrNoShop {
		return tr(cx.Language, "Your business has no shop yet: open it from the business space, then send your photo again.", "Votre entreprise n’a pas encore de boutique : ouvrez-la depuis l’espace entreprise, puis renvoyez votre photo.") + link
	}
	if err == publishing.ErrNotSupplier {
		return tr(cx.Language, "To publish offers, sign your business up as a supplier:", "Pour publier des offres, inscrivez votre entreprise comme fournisseur :") + link
	}
	return tr(cx.Language, "I could not check your business. Try again in a moment.", "Je n’ai pas pu vérifier votre entreprise. Réessayez dans un instant.")
}

func (p *ConversationProcessor) askCategory(ctx context.Context, cx *domain.ConversationContext) *ProcessResult {
	d := cx.Publishing
	cats, err := p.publishDesk.Categories(ctx)
	if err != nil || len(cats) == 0 {
		return p.publishReply(cx, tr(cx.Language, "I could not load the categories. Try again in a moment.", "Je n’ai pas pu charger les catégories. Réessayez dans un instant."))
	}
	d.Step, d.Choices = pubCategory, nil
	var lines, names []string
	for i, c := range cats {
		if i == 8 {
			break
		}
		d.Choices = append(d.Choices, c.ID)
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, c.Name))
		names = append(names, c.Name)
	}
	return p.publishReply(cx, tr(cx.Language, "Which category fits best?\n", "Quelle catégorie convient le mieux ?\n")+strings.Join(lines, "\n")+"\n"+tr(cx.Language, "Write its number or its name.", "Écrivez son numéro ou son nom."), names...)
}

func (p *ConversationProcessor) pickCategory(ctx context.Context, d *domain.ChatPublishing, text string) *domain.Category {
	cats, err := p.publishDesk.Categories(ctx)
	if err != nil {
		return nil
	}
	if n, err := strconv.Atoi(strings.TrimSpace(text)); err == nil && n >= 1 && n <= len(d.Choices) {
		for i := range cats {
			if cats[i].ID == d.Choices[n-1] {
				return &cats[i]
			}
		}
	}
	text = strings.ToLower(strings.TrimSpace(text))
	for i := range cats {
		if text != "" && strings.ToLower(cats[i].Name) == text {
			return &cats[i]
		}
	}
	return nil
}

func priceText(d *domain.ChatPublishing) string {
	if d.Price <= 0 {
		return "—"
	}
	return formatPrice(d.Price, d.Currency)
}

// publishProgress says what was understood and asks for what is missing, one thing at a time.
func (p *ConversationProcessor) publishProgress(ctx context.Context, cx *domain.ConversationContext, target *publishing.Target) *ProcessResult {
	d := cx.Publishing
	if d.CategoryID == "" && d.Title != "" {
		if c, err := p.publishDesk.GuessCategory(ctx, d.Title, d.Description); err == nil && c != nil {
			d.CategoryID, d.CategoryName = c.ID, c.Name
		}
	}
	// A category nothing fitted is asked last, once the rest is known.
	if d.CategoryID == "" && d.Title != "" && d.Price > 0 && d.Currency != "" {
		return p.askCategory(ctx, cx)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", tr(cx.Language, "Here is what I understood:", "Voici ce que j’ai compris :"))
	kind := tr(cx.Language, "Product", "Produit")
	if d.Service {
		kind = tr(cx.Language, "Service", "Service")
	}
	fmt.Fprintf(&b, "• %s : %s\n", kind, orDash(d.Title))
	fmt.Fprintf(&b, "• %s : %s%s\n", tr(cx.Language, "Price", "Prix"), priceText(d), map[bool]string{true: " (" + tr(cx.Language, "negotiable", "négociable") + ")", false: ""}[d.Negotiable])
	if d.Quantity > 0 {
		fmt.Fprintf(&b, "• Stock : %d\n", d.Quantity)
	}
	if d.CategoryName != "" {
		fmt.Fprintf(&b, "• %s : %s\n", tr(cx.Language, "Category", "Catégorie"), d.CategoryName)
	}
	if d.Description != "" {
		fmt.Fprintf(&b, "• %s : %s\n", tr(cx.Language, "Details", "Détails"), d.Description)
	}
	fmt.Fprintf(&b, "• %s : %d\n", tr(cx.Language, "Photos", "Photos"), len(d.Photos))

	switch {
	case d.Title == "":
		d.Step = pubCollect
		b.WriteString(tr(cx.Language, "What is it called? Write its name.", "Comment s’appelle-t-il ? Écrivez son nom."))
	case d.Price <= 0:
		d.Step = pubCollect
		b.WriteString(tr(cx.Language, "What is the price? For example “12 $” or “25 000 FC”.", "Quel est le prix ? Par exemple « 12 $ » ou « 25 000 FC »."))
	case d.Currency == "":
		d.Step = pubCollect
		b.WriteString(tr(cx.Language, "In dollars or in francs?", "En dollars ou en francs ?"))
		return p.publishReply(cx, b.String(), tr(cx.Language, "Dollars ($)", "Dollars ($)"), tr(cx.Language, "Francs (FC)", "Francs (FC)"))
	case len(d.Photos) == 0:
		d.Step = pubCollect
		b.WriteString(tr(cx.Language, "Send a photo too: offers with a photo sell much better.", "Envoyez aussi une photo : une offre avec photo se vend bien mieux."))
		return p.publishReply(cx, b.String(), tr(cx.Language, "Publish without a photo", "Publier sans photo"))
	default:
		d.Step = pubConfirm
		fmt.Fprintf(&b, tr(cx.Language, "Publish this offer in “%s”?", "Publier cette offre dans « %s » ?"), target.OrganizationName)
		return p.publishReply(cx, b.String(), tr(cx.Language, "Yes, publish", "Oui, publier"), tr(cx.Language, "Change", "Modifier"), tr(cx.Language, "Cancel", "Annuler"))
	}
	return p.publishReply(cx, b.String())
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func (p *ConversationProcessor) publishNow(ctx context.Context, cx *domain.ConversationContext, userID string, target *publishing.Target) *ProcessResult {
	d := cx.Publishing
	listing, err := p.publishDesk.Publish(ctx, userID, target, publishing.Draft{
		Fields: publishing.Fields{Title: d.Title, Description: d.Description, Price: d.Price, Currency: d.Currency, Service: d.Service, Negotiable: d.Negotiable, Quantity: d.Quantity},
		Photos: d.Photos, CategoryID: d.CategoryID})
	if err != nil && listing == nil {
		return p.publishReply(cx, tr(cx.Language, "I could not publish it: ", "Je n’ai pas pu la publier : ")+err.Error()+"\n"+tr(cx.Language, "Your draft is kept. Write “change” or try again.", "Votre brouillon est gardé. Écrivez « modifier » ou réessayez."),
			tr(cx.Language, "Yes, publish", "Oui, publier"), tr(cx.Language, "Change", "Modifier"))
	}
	cx.Publishing = nil
	link := ""
	if p.webURL != "" {
		link = "\n" + tr(cx.Language, "Manage it here: ", "La gérer ici : ") + p.webURL + "/business/catalogue"
	}
	if err != nil { // saved, but not on sale yet (it waits for a check)
		return p.publishReply(cx, fmt.Sprintf(tr(cx.Language, "“%s” is saved; it is not on sale yet.", "« %s » est enregistrée ; elle n’est pas encore en vente."), d.Title)+link)
	}
	return p.publishReply(cx, fmt.Sprintf(tr(cx.Language, "Published! “%s” at %s is now visible to buyers.", "Publiée ! « %s » à %s est maintenant visible des acheteurs."), d.Title, priceText(d))+link+"\n"+tr(cx.Language, "Send another photo to publish more.", "Envoyez une autre photo pour en publier d’autres."))
}
