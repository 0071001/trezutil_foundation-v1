package whatsapp

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// Headers carrying the HMAC-SHA256 of the raw webhook body.
const (
	metaSignatureHeader  = "X-Hub-Signature-256" // Meta, signed with the app secret
	kapsoSignatureHeader = "X-Webhook-Signature" // Kapso, signed with the webhook's secret key
)

// Config holds WhatsApp adapter configuration.
type Config struct {
	VerifyToken string
	// WebhookSecret is the Meta app secret (webhooks received from Meta).
	WebhookSecret string
	// KapsoWebhookSecret is the secret key of a Kapso webhook, whether it sends
	// Kapso's own payload (kind "kapso") or forwards Meta's (kind "meta").
	KapsoWebhookSecret string
}

// SignatureFromHeader returns the webhook signature of a request. Kapso's header
// comes first: a forwarded request is signed by Kapso, whatever else it carries.
func SignatureFromHeader(h http.Header) string {
	if signature := h.Get(kapsoSignatureHeader); signature != "" {
		return signature
	}
	return h.Get(metaSignatureHeader)
}

// Adapter handles WhatsApp provider-specific parsing, verification, and outbound mapping.
type Adapter struct {
	config Config
}

// NewAdapter creates a new WhatsApp adapter.
func NewAdapter(config Config) *Adapter {
	return &Adapter{config: config}
}

// VerifyWebhook verifies the webhook signature using HMAC-SHA256.
func (a *Adapter) VerifyWebhook(r *http.Request) error {
	if !a.hasSecret() {
		return fmt.Errorf("webhook secret not configured")
	}
	signature := SignatureFromHeader(r.Header)
	if signature == "" {
		return fmt.Errorf("missing webhook signature")
	}
	body, err := readBody(r)
	if err != nil {
		return fmt.Errorf("failed to read body: %w", err)
	}
	return a.VerifyWebhookSignature(body, signature)
}

// VerifyWebhookSignature verifies a webhook signature from raw body and signature string.
func (a *Adapter) VerifyWebhookSignature(body []byte, signature string) error {
	if !a.hasSecret() {
		return fmt.Errorf("webhook secret not configured")
	}
	if signature == "" {
		return fmt.Errorf("missing webhook signature")
	}
	if !a.verifySignature(body, signature) {
		return fmt.Errorf("invalid webhook signature")
	}
	return nil
}

// ParsePayload parses the raw body, in Meta's format or Kapso's, into a
// ProviderPayload.
func (a *Adapter) ParsePayload(body []byte) (*ProviderPayload, error) {
	var payload ProviderPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse payload: %w", err)
	}
	if len(payload.Entry) == 0 {
		entries, err := kapsoEntries(body)
		if err != nil {
			return nil, err
		}
		payload.Entry = entries
	}
	return &payload, nil
}

// ParseInbound converts a provider payload into channel, sender, conversation ID, WABA ID, and domain messages.
func (a *Adapter) ParseInbound(payload *ProviderPayload) (domain.Channel, string, string, string, []domain.Message, error) {
	if len(payload.Entry) == 0 {
		return "", "", "", "", nil, fmt.Errorf("no entries in payload")
	}
	entry := payload.Entry[0]
	if len(entry.Changes) == 0 {
		return "", "", "", "", nil, fmt.Errorf("no changes in entry")
	}
	value := entry.Changes[0].Value
	channel := domain.ChannelWhatsApp
	senderPhone := ""
	conversationExternalID := ""
	// Meta puts the WhatsApp Business Account ID on the entry, not in the value.
	wabaID := entry.ID
	if len(value.Contacts) > 0 {
		senderPhone = value.Contacts[0].WaID
	}
	if len(value.Conversations) > 0 {
		conversationExternalID = value.Conversations[0].ID
	}
	var messages []domain.Message
	for _, msg := range value.Messages {
		// A reaction (an emoji on a message) asks for nothing: no reply.
		if msg.Type == "reaction" {
			continue
		}
		dm, err := a.parseMessage(msg, conversationExternalID)
		if err != nil {
			return "", "", "", "", nil, err
		}
		messages = append(messages, dm)
	}
	return channel, senderPhone, conversationExternalID, wabaID, messages, nil
}

func (a *Adapter) parseMessage(msg ProviderMessage, conversationExternalID string) (domain.Message, error) {
	timestamp, err := parseTimestamp(msg.Timestamp)
	if err != nil {
		return domain.Message{}, fmt.Errorf("invalid timestamp: %w", err)
	}
	msgID := msg.ID
	if msgID == "" {
		return domain.Message{}, fmt.Errorf("message ID is required")
	}
	senderID := msg.From
	if senderID == "" {
		return domain.Message{}, fmt.Errorf("sender ID is required")
	}
	msgType := parseMessageType(msg.Type)
	content := &domain.MessageContent{
		Data: make(map[string]interface{}),
	}
	// A tapped button or list row is read as the message it stands for.
	choice, answersAction := msg.choice()
	if choice != "" {
		msgType = domain.MessageTypeText
	}
	switch msgType {
	case domain.MessageTypeText:
		if msg.Text != nil {
			content.Text = capInboundText(msg.Text.Body)
		}
		if choice != "" {
			content.Text = choice
		}
		if answersAction != "" {
			content.Data[AnswersActionKey] = answersAction
		}
	case domain.MessageTypeImage, domain.MessageTypeVideo, domain.MessageTypeAudio, domain.MessageTypeDocument:
		var mediaURL string
		var caption string
		if msg.Image != nil {
			mediaURL = msg.Image.URL
			caption = msg.Image.Caption
			if msg.Image.ID != "" {
				content.Data["media_id"] = msg.Image.ID // Meta sends an id; the address is asked for with it
			}
		} else if msg.Video != nil {
			mediaURL = msg.Video.URL
			caption = msg.Video.Caption
		} else if msg.Audio != nil {
			mediaURL = msg.Audio.URL
			caption = msg.Audio.Caption
		} else if msg.Document != nil {
			mediaURL = msg.Document.URL
			caption = msg.Document.Caption
		}
		if mediaURL != "" {
			content.MediaURLs = []string{mediaURL}
		}
		if caption != "" {
			content.Text = caption
		}
		content.Data["type"] = string(msgType)
	case domain.MessageTypeLocation:
		if msg.Location != nil {
			content.Data["latitude"] = msg.Location.Latitude
			content.Data["longitude"] = msg.Location.Longitude
			content.Data["name"] = msg.Location.Name
			content.Data["address"] = msg.Location.Address
		}
	default:
		content.Text = msg.Type
		content.Data["type"] = string(msgType)
	}
	return domain.Message{
		ID:             msgID,
		ConversationID: conversationExternalID,
		Direction:      domain.MessageDirectionInbound,
		Type:           msgType,
		SenderID:       senderID,
		Content:        content,
		ExternalRef:    msgID,
		IdempotencyKey: msgID,
		// No Language: a WhatsApp message carries none, so the conversation's
		// own language, else the platform default, answers it.
		CreatedAt: timestamp,
	}, nil
}

// BuildOutbound transforms a ConversationResponse into WhatsApp outbound messages.
func (a *Adapter) BuildOutbound(response *domain.ConversationResponse) ([]OutboundMessage, error) {
	var messages []OutboundMessage
	if response.Text != "" {
		messages = append(messages, OutboundMessage{
			Type: "text",
			Text: response.Text,
		})
	}
	for _, card := range response.Cards {
		var buttons []OutboundButton
		for k, v := range card.Data {
			buttons = append(buttons, OutboundButton{ID: k, Title: fmt.Sprintf("%v", v)})
		}
		if len(buttons) > 0 {
			messages = append(messages, OutboundMessage{
				Type:            "interactive",
				InteractiveType: "button",
				Body:            card.Title,
				Footer:          card.Description,
				Buttons:         buttons,
			})
		}
	}
	for _, action := range response.Actions {
		messages = append(messages, OutboundMessage{
			Type:            "interactive",
			InteractiveType: "button",
			Body:            action.Label,
			Buttons:         []OutboundButton{{ID: string(action.ActionType), Title: action.Label}},
		})
	}
	if response.Confirmation != nil {
		messages = append(messages, OutboundMessage{Type: "text", Text: response.Confirmation.Summary})
	}
	if len(messages) == 0 {
		messages = append(messages, OutboundMessage{Type: "text", Text: "OK"})
	}
	return messages, nil
}

func (a *Adapter) hasSecret() bool {
	return a.config.WebhookSecret != "" || a.config.KapsoWebhookSecret != ""
}

func (a *Adapter) verifySignature(body []byte, signature string) bool {
	if len(signature) > 7 && signature[:7] == "sha256=" {
		signature = signature[7:]
	}
	for _, secret := range []string{a.config.WebhookSecret, a.config.KapsoWebhookSecret} {
		// An unset secret must never verify anything: anyone can sign with an empty key.
		if secret == "" {
			continue
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(body)
		if hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(signature)) {
			return true
		}
	}
	return false
}

func readBody(r *http.Request) ([]byte, error) {
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(r.Body); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parseTimestamp(ts string) (int64, error) {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		sec, err2 := strconv.ParseInt(ts, 10, 64)
		if err2 != nil {
			return 0, err
		}
		return sec, nil
	}
	return t.Unix(), nil
}

// parseMessageType never fails: refusing a kind it does not know (sticker,
// button, contacts…) would make the provider redeliver it again and again.
func parseMessageType(t string) domain.MessageType {
	switch t {
	case "text":
		return domain.MessageTypeText
	case "image":
		return domain.MessageTypeImage
	case "video":
		return domain.MessageTypeVideo
	case "audio":
		return domain.MessageTypeAudio
	case "document":
		return domain.MessageTypeDocument
	case "location":
		return domain.MessageTypeLocation
	default:
		return domain.MessageTypeSystem
	}
}

// Provider types (infrastructure only - NOT in domain)
type ProviderPayload struct {
	Object string          `json:"object"`
	Entry  []ProviderEntry `json:"entry"`
}
type ProviderEntry struct {
	ID      string           `json:"id"` // WhatsApp Business Account ID
	Changes []ProviderChange `json:"changes"`
}
type ProviderChange struct {
	Value ProviderValue `json:"value"`
}
type ProviderValue struct {
	Messages      []ProviderMessage      `json:"messages"`
	Contacts      []ProviderContact      `json:"contacts"`
	Conversations []ProviderConversation `json:"conversations"`
	// Statuses report what became of messages we sent: sent, delivered, read or failed.
	Statuses []ProviderStatus `json:"statuses"`
}

// ProviderStatus is one status of a message we sent.
type ProviderStatus struct {
	ID     string `json:"id"` // the id the send answered with
	Status string `json:"status"`
	Errors []struct {
		Code  int    `json:"code"`
		Title string `json:"title"`
	} `json:"errors"`
}
type ProviderMessage struct {
	ID        string            `json:"id"`
	From      string            `json:"from"`
	To        string            `json:"to"`
	Timestamp string            `json:"timestamp"`
	Type      string            `json:"type"`
	Text      *ProviderText     `json:"text"`
	Image     *ProviderMedia    `json:"image"`
	Video     *ProviderMedia    `json:"video"`
	Audio     *ProviderMedia    `json:"audio"`
	Document  *ProviderMedia    `json:"document"`
	Location  *ProviderLocation `json:"location"`
	// Interactive is a tapped reply button or list row; Button a template's.
	Interactive *ProviderInteractive    `json:"interactive"`
	Button      *ProviderTemplateButton `json:"button"`
}

// AnswersActionKey is the message data naming the action a confirmation button
// answers.
const AnswersActionKey = "answers_action_id"

type ProviderInteractive struct {
	ButtonReply *ProviderChoice `json:"button_reply"`
	ListReply   *ProviderChoice `json:"list_reply"`
}
type ProviderChoice struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}
type ProviderTemplateButton struct {
	Text string `json:"text"`
}

// choice is the message a tapped button or row stands for, if it is one.
func (m ProviderMessage) choice() (text, actionID string) {
	switch {
	case m.Interactive != nil && m.Interactive.ButtonReply != nil:
		return readChoice(m.Interactive.ButtonReply.ID, m.Interactive.ButtonReply.Title)
	case m.Interactive != nil && m.Interactive.ListReply != nil:
		return readChoice(m.Interactive.ListReply.ID, m.Interactive.ListReply.Title)
	case m.Button != nil:
		return m.Button.Text, ""
	}
	return "", ""
}

type ProviderText struct {
	Body       string `json:"body"`
	PreviewURL bool   `json:"preview_url"`
}
type ProviderMedia struct {
	ID       string `json:"id"`
	MIMEType string `json:"mime_type"`
	Caption  string `json:"caption"`
	URL      string `json:"url"`
}
type ProviderLocation struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	Name      string  `json:"name"`
	Address   string  `json:"address"`
}
type ProviderContact struct {
	Profile ProviderContactProfile `json:"profile"`
	WaID    string                 `json:"wa_id"`
}
type ProviderContactProfile struct {
	DisplayName string `json:"display_name"`
}
type ProviderConversation struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"image_url"`
	Status   string `json:"status"`
}

// Outbound types (infrastructure only - NOT in domain)
type OutboundMessage struct {
	Type            string           `json:"type"`
	Text            string           `json:"text,omitempty"`
	PreviewURL      bool             `json:"preview_url,omitempty"`
	InteractiveType string           `json:"interactive_type,omitempty"`
	Body            string           `json:"body,omitempty"`
	Footer          string           `json:"footer,omitempty"`
	Buttons         []OutboundButton `json:"buttons,omitempty"`
	// ImageURL is the public https address of a photo.
	ImageURL string `json:"image_url,omitempty"`
	// ListButton opens a list of Sections; Prompt introduces the choices when
	// Body is sent on its own because it is too long.
	ListButton string            `json:"list_button,omitempty"`
	Sections   []OutboundSection `json:"sections,omitempty"`
	Prompt     string            `json:"prompt,omitempty"`
}
type OutboundSection struct {
	Title string        `json:"title,omitempty"`
	Rows  []OutboundRow `json:"rows,omitempty"`
}
type OutboundRow struct {
	ID          string `json:"id,omitempty"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
}
type OutboundButton struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
	URL   string `json:"url,omitempty"`
}

// maxInboundText is the longest message taken from a sender (WhatsApp itself stops at 4096 characters): more is cut,
// so a crafted body cannot make the assistant, a paid model, read a book.
const maxInboundText = 4000

func capInboundText(text string) string {
	if r := []rune(text); len(r) > maxInboundText {
		return string(r[:maxInboundText])
	}
	return text
}
