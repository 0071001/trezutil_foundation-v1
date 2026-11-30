package whatsapp

import (
	"context"
	"strings"
)

// The rich kinds of OutboundMessage.
const (
	OutboundImage        = "image"         // ImageURL, with Body as its caption
	OutboundReplyButtons = "reply_buttons" // Body and up to three Buttons
	OutboundList         = "list"          // Body, and Sections opened by ListButton
)

// The limits WhatsApp sets on an interactive message.
const (
	MaxReplyButtons = 3
	MaxButtonTitle  = 20
	MaxListRows     = 10
	MaxRowTitle     = 24

	maxRowDescription = 72
	maxFooter         = 60
	maxRowID          = 200
	maxButtonID       = 256
	maxInteractive    = 1024 // body of a message with buttons or a list
	maxCaption        = 1024
)

// Prefixes of the identifiers this platform gives its buttons and list rows.
const (
	sayPrefix     = "say:"     // say:<message the choice sends>
	confirmPrefix = "confirm:" // confirm:<action ID>:<answer>
)

// SayID identifies a choice that sends text as if the person had typed it.
func SayID(text string) string { return sayPrefix + text }

// ConfirmID identifies the answer to one confirmation.
func ConfirmID(actionID, answer string) string { return confirmPrefix + actionID + ":" + answer }

// readChoice is what a tapped choice says: the message to process and, for a
// confirmation button, the action it answers. An identifier made elsewhere says
// its title.
func readChoice(id, title string) (text, actionID string) {
	if rest, ok := strings.CutPrefix(id, sayPrefix); ok {
		return rest, ""
	}
	if rest, ok := strings.CutPrefix(id, confirmPrefix); ok {
		if i := strings.LastIndex(rest, ":"); i > 0 {
			return rest[i+1:], rest[:i]
		}
	}
	return title, ""
}

// Shorten cuts text to limit characters, ending with "…" when it was longer.
func Shorten(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}

func (s *Sender) sendImage(ctx context.Context, to string, m OutboundMessage) error {
	image := map[string]interface{}{"link": m.ImageURL}
	if m.Body != "" {
		image["caption"] = Shorten(m.Body, maxCaption)
	}
	return s.post(ctx, map[string]interface{}{
		"messaging_product": "whatsapp", "recipient_type": "individual",
		"to": strings.TrimPrefix(to, "+"), "type": "image", "image": image,
	})
}

// sendInteractive sends buttons or a list. A text too long for their body goes
// first on its own, and the choices follow under Prompt.
func (s *Sender) sendInteractive(ctx context.Context, to string, m OutboundMessage) error {
	body := m.Body
	if len([]rune(body)) > maxInteractive {
		if err := s.SendText(ctx, to, body); err != nil {
			return err
		}
		body = m.Prompt
	}
	interactive := map[string]interface{}{"body": map[string]string{"text": body}}
	if m.Footer != "" {
		interactive["footer"] = map[string]string{"text": Shorten(m.Footer, maxFooter)}
	}
	if m.Type == OutboundReplyButtons {
		var buttons []interface{}
		for i, b := range m.Buttons {
			if i == MaxReplyButtons {
				break
			}
			buttons = append(buttons, map[string]interface{}{"type": "reply", "reply": map[string]string{
				"id": cut(b.ID, maxButtonID), "title": Shorten(b.Title, MaxButtonTitle)}})
		}
		interactive["type"] = "button"
		interactive["action"] = map[string]interface{}{"buttons": buttons}
	} else {
		var sections []interface{}
		left := MaxListRows
		for _, section := range m.Sections {
			var rows []interface{}
			for _, r := range section.Rows {
				if left == 0 {
					break
				}
				left--
				row := map[string]string{"id": cut(r.ID, maxRowID), "title": Shorten(r.Title, MaxRowTitle)}
				if r.Description != "" {
					row["description"] = Shorten(r.Description, maxRowDescription)
				}
				rows = append(rows, row)
			}
			if len(rows) > 0 {
				sections = append(sections, map[string]interface{}{"title": Shorten(section.Title, MaxRowTitle), "rows": rows})
			}
		}
		interactive["type"] = "list"
		interactive["action"] = map[string]interface{}{"button": Shorten(m.ListButton, MaxButtonTitle), "sections": sections}
	}
	return s.post(ctx, map[string]interface{}{
		"messaging_product": "whatsapp", "recipient_type": "individual",
		"to": strings.TrimPrefix(to, "+"), "type": "interactive", "interactive": interactive,
	})
}

// cut limits an identifier to limit characters, without adding any.
func cut(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

// plainText is the same choices written out, for when WhatsApp refuses them.
func plainText(m OutboundMessage) string {
	lines := []string{m.Body}
	for _, b := range m.Buttons {
		lines = append(lines, "• "+b.Title)
	}
	for _, section := range m.Sections {
		for _, r := range section.Rows {
			line := "• " + r.Title
			if r.Description != "" {
				line += " — " + r.Description
			}
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}
