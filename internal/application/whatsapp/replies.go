package whatsapp

import (
	"context"
	"fmt"
	"net/url"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// maxResults is how many results the reply text lists, so how many are offered
// as photos and choices.
const maxResults = 5

// replyMessages is what a response says on WhatsApp: the photos, then the text
// with the choices that fit it (confirm or cancel, a date, a result, a
// suggestion). Cards and confirmation data serve the web; sent here they would
// show internal identifiers.
func replyMessages(response *domain.ConversationResponse, photos []whatsappinfra.OutboundMessage) []whatsappinfra.OutboundMessage {
	text := strings.TrimSpace(response.Text)
	if text == "" {
		return nil
	}
	fr := strings.HasPrefix(strings.ToLower(response.Language), "fr")
	word := func(en, french string) string {
		if fr {
			return french
		}
		return en
	}
	message := whatsappinfra.OutboundMessage{Type: "text", Text: text}
	list := func(button string, sections ...whatsappinfra.OutboundSection) {
		message = whatsappinfra.OutboundMessage{Type: whatsappinfra.OutboundList, Body: text, ListButton: button,
			Sections: sections, Prompt: word("Choose:", "Choisissez :")}
	}
	buttons := func(choices ...whatsappinfra.OutboundButton) {
		message = whatsappinfra.OutboundMessage{Type: whatsappinfra.OutboundReplyButtons, Body: text, Buttons: choices,
			Prompt: word("Choose:", "Choisissez :")}
	}

	suggestions, _ := response.Metadata["suggestions"].([]string)
	dates, _ := response.Metadata[conversation.DateOptionsKey].([]conversation.DateOption)
	results := searchResults(response)

	menu, hasMenu := response.Metadata[conversation.MenuKey].(conversation.Menu)

	switch {
	case hasMenu:
		sections := make([]whatsappinfra.OutboundSection, 0, len(menu.Sections))
		for _, s := range menu.Sections {
			rows := make([]whatsappinfra.OutboundRow, 0, len(s.Items))
			for _, item := range s.Items {
				rows = append(rows, whatsappinfra.OutboundRow{ID: whatsappinfra.SayID(item.Command), Title: item.Title, Description: item.Detail})
			}
			sections = append(sections, whatsappinfra.OutboundSection{Title: s.Title, Rows: rows})
		}
		list(menu.Button, sections...)

	case response.Confirmation != nil:
		answer := func(said, title string) whatsappinfra.OutboundButton {
			id := whatsappinfra.SayID(said)
			if action := response.Confirmation.ActionID; action != "" {
				id = whatsappinfra.ConfirmID(action, said)
			}
			return whatsappinfra.OutboundButton{ID: id, Title: title}
		}
		buttons(answer(word("yes", "oui"), word("Yes, confirm", "Oui, confirmer")),
			answer(word("no", "non"), word("No, cancel", "Non, annuler")))

	case len(dates) > 0:
		rows := make([]whatsappinfra.OutboundRow, 0, len(dates))
		for _, d := range dates {
			rows = append(rows, whatsappinfra.OutboundRow{ID: whatsappinfra.SayID(d.Value), Title: d.Title, Description: d.Detail})
		}
		list(word("Pick a date", "Choisir une date"), whatsappinfra.OutboundSection{Title: "Dates", Rows: rows})
		message.Footer = word("Another date? Type it, e.g. “12/12 10am”", "Autre date ? Écrivez-la : « 12/12 à 10h »")

	case len(results) > 0:
		rows := make([]whatsappinfra.OutboundRow, 0, len(results))
		for i, r := range results {
			rows = append(rows, whatsappinfra.OutboundRow{
				ID:          whatsappinfra.SayID(fmt.Sprintf(word("Tell me about number %d", "Parle-moi du numéro %d"), i+1)),
				Title:       fmt.Sprintf("%d. %s", i+1, r.Title),
				Description: priceAndPlace(r),
			})
		}
		sections := []whatsappinfra.OutboundSection{{Title: word("Results", "Résultats"), Rows: rows}}
		// The first suggestion opens result 1, which has its own row.
		if len(suggestions) > 1 {
			sections = append(sections, whatsappinfra.OutboundSection{Title: word("Refine", "Affiner"), Rows: suggestionRows(suggestions[1:])})
		}
		list(word("See the choices", "Voir les choix"), sections...)

	case fitButtons(suggestions):
		choices := make([]whatsappinfra.OutboundButton, 0, len(suggestions))
		for _, s := range suggestions {
			choices = append(choices, whatsappinfra.OutboundButton{ID: whatsappinfra.SayID(s), Title: s})
		}
		buttons(choices...)

	case len(suggestions) > 0:
		list(word("Choose", "Choisir"), whatsappinfra.OutboundSection{Title: word("Suggestions", "Suggestions"), Rows: suggestionRows(suggestions)})
	}
	return append(append([]whatsappinfra.OutboundMessage{}, photos...), message)
}

// addPaymentLink tells where a new order is paid: payment is not taken in the
// chat, so "pay it when you're ready" needs a place.
func (b *Bridge) addPaymentLink(response *domain.ConversationResponse) {
	// A reply offering to pay here already says how.
	if response == nil || b.webURL == "" || response.Metadata["action_type"] != string(domain.ActionCreateOrder) || response.Metadata[conversation.CheckoutKey] != nil {
		return
	}
	data, _ := response.Metadata["result_data"].(map[string]interface{})
	id, _ := data["order_id"].(string)
	if id == "" {
		return
	}
	intro := "To pay it, sign in with this number here:"
	if strings.HasPrefix(strings.ToLower(response.Language), "fr") {
		intro = "Pour la payer, connectez-vous avec ce numéro ici :"
	}
	response.Text += "\n" + intro + "\n" + b.webURL + "/purchases/" + url.PathEscape(id)
	// The usual follow-ups ("show my orders") are not things the chat can do.
	delete(response.Metadata, "suggestions")
}

// fitButtons reports whether the suggestions can be shown whole as buttons.
func fitButtons(suggestions []string) bool {
	if len(suggestions) == 0 || len(suggestions) > whatsappinfra.MaxReplyButtons {
		return false
	}
	for _, s := range suggestions {
		if utf8.RuneCountInString(s) > whatsappinfra.MaxButtonTitle {
			return false
		}
	}
	return true
}

func suggestionRows(suggestions []string) []whatsappinfra.OutboundRow {
	rows := make([]whatsappinfra.OutboundRow, 0, len(suggestions))
	for _, s := range suggestions {
		row := whatsappinfra.OutboundRow{ID: whatsappinfra.SayID(s), Title: s}
		// A row title is short: the whole suggestion goes under a cut one.
		if utf8.RuneCountInString(s) > whatsappinfra.MaxRowTitle {
			row.Description = s
		}
		rows = append(rows, row)
	}
	return rows
}

// searchResults are the results a search reply lists.
func searchResults(response *domain.ConversationResponse) []domain.SearchResult {
	data, _ := response.Metadata["result_data"].(map[string]interface{})
	items, _ := data["items"].([]domain.SearchResult)
	if len(items) > maxResults {
		items = items[:maxResults]
	}
	return items
}

func priceAndPlace(r domain.SearchResult) string {
	var parts []string
	if price := priceText(r.PriceAmount, r.PriceCurrency); price != "" {
		parts = append(parts, price)
	}
	if r.Location != nil && r.Location.Neighborhood != nil && *r.Location.Neighborhood != "" {
		parts = append(parts, *r.Location.Neighborhood)
	}
	return strings.Join(parts, " · ")
}

func priceText(amount float64, currency string) string {
	if currency == "" {
		return ""
	}
	if amount == float64(int64(amount)) {
		return fmt.Sprintf("%d %s", int64(amount), currency)
	}
	return fmt.Sprintf("%.2f %s", amount, currency)
}

// photos are the pictures of what a response shows: the listed results, or the
// one listing being looked at.
func (b *Bridge) photos(ctx context.Context, response *domain.ConversationResponse) []whatsappinfra.OutboundMessage {
	var photos []whatsappinfra.OutboundMessage
	add := func(address, caption string) {
		if sendablePhoto(address) {
			photos = append(photos, whatsappinfra.OutboundMessage{Type: whatsappinfra.OutboundImage, ImageURL: address, Body: caption})
		}
	}
	// Pictures a flow chose itself (a restaurant's menu), each with its line.
	if listed, ok := response.Metadata["photos"].([]map[string]string); ok {
		for _, p := range listed {
			add(p["url"], p["caption"])
		}
	}
	for i, r := range searchResults(response) {
		if r.PrimaryMediaURL == nil {
			continue
		}
		caption := fmt.Sprintf("%d. %s", i+1, r.Title)
		if detail := priceAndPlace(r); detail != "" {
			caption += " — " + detail
		}
		add(*r.PrimaryMediaURL, caption)
	}
	listing, ok := response.Metadata["result_data"].(*domain.Listing)
	if !ok || listing == nil || b.media == nil {
		return photos
	}
	media, err := b.media.FindByListingID(ctx, listing.ID)
	if err != nil {
		b.logger.Warn().Err(err).Str("listing_id", listing.ID).Msg("Listing photo not read")
		return photos
	}
	address := ""
	for _, m := range media {
		if m.Type == domain.MediaTypeImage && sendablePhoto(m.URL) && (address == "" || m.Primary) {
			address = m.URL
		}
	}
	caption := listing.Title
	if price := priceText(listing.PriceAmount, listing.PriceCurrency); price != "" {
		caption += " — " + price
	}
	add(address, caption)
	return photos
}

// sendablePhoto reports whether WhatsApp can fetch and show the address: a
// public https link that is not in a format it refuses.
func sendablePhoto(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return false
	}
	switch strings.ToLower(path.Ext(u.Path)) {
	case ".webp", ".svg", ".gif", ".avif", ".heic":
		return false
	}
	return true
}
