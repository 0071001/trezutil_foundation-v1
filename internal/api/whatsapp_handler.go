package api

import (
	"bytes"
	"context"
	"crypto/subtle"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
	"github.com/trezutil/trezutil/packages/observability"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// webhookProcessingTimeout bounds the work done for one webhook.
const webhookProcessingTimeout = 90 * time.Second

type WebhookService interface {
	VerifyWebhook(body []byte, signature string) error
	ProcessWebhook(ctx context.Context, channel domain.Channel, senderPhone string, conversationExternalID string, wabaID string, messages []domain.Message) (*domain.ConversationResponse, error)
}

// InboundQueue stores incoming messages durably, to be handled afterwards.
type InboundQueue interface {
	Accept(ctx context.Context, accountID, sender, conversationRef string, messages []domain.Message) error
}

type WhatsappHandler struct {
	service WebhookService
	adapter *whatsappinfra.Adapter
	queue   InboundQueue
}

// WithQueue answers a webhook as soon as its messages are stored, instead of
// handling them while the provider waits.
func (h *WhatsappHandler) WithQueue(queue InboundQueue) *WhatsappHandler {
	h.queue = queue
	return h
}

func NewWhatsappHandler(service WebhookService, adapters ...*whatsappinfra.Adapter) *WhatsappHandler {
	var adapter *whatsappinfra.Adapter
	if len(adapters) > 0 && adapters[0] != nil {
		adapter = adapters[0]
	} else {
		secret := os.Getenv("WHATSAPP_WEBHOOK_SECRET")
		if secret == "" {
			secret = os.Getenv("WHATSAPP_APP_SECRET")
		}
		adapter = whatsappinfra.NewAdapter(whatsappinfra.Config{
			WebhookSecret:      secret,
			KapsoWebhookSecret: os.Getenv("KAPSO_WEBHOOK_SECRET"),
		})
	}

	return &WhatsappHandler{
		service: service,
		adapter: adapter,
	}
}

type WhatsAppHandler = WhatsappHandler

func NewWhatsAppHandler(service WebhookService, adapters ...*whatsappinfra.Adapter) *WhatsAppHandler {
	return NewWhatsappHandler(service, adapters...)
}

// maxMessageAge: a signed message older than this is ignored. Messages already handled are remembered for 30 days
// (the inbox's retention), after which a captured copy of the signed body could no longer be told from a new
// message; providers retry for days, not weeks, so nothing genuine is that old.
// webhookClock is the clock used to judge a message's age (replaced in tests whose fixtures carry fixed times).
var webhookClock = time.Now

const maxMessageAge = 14 * 24 * 60 * 60

// freshMessages drops messages whose own timestamp is older than maxMessageAge. A message without a usable
// timestamp is kept: it is deduplicated by its id like any other.
func freshMessages(messages []domain.Message, now int64) []domain.Message {
	out := messages[:0:0]
	for _, m := range messages {
		if m.CreatedAt > 0 && now-m.CreatedAt > maxMessageAge {
			continue
		}
		out = append(out, m)
	}
	return out
}

func (h *WhatsappHandler) WebhookH(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, ErrorResponse{Error: Error{
			Code:    "WEBHOOK_READ_FAILED",
			Message: "Failed to read webhook body",
		}}, http.StatusBadRequest)
		return
	}

	signature := whatsappinfra.SignatureFromHeader(r.Header)
	if h.service != nil {
		if err := h.service.VerifyWebhook(body, signature); err != nil {
			observability.SecurityEvents.Inc("whatsapp_signature_invalid")
			writeJSON(w, ErrorResponse{Error: Error{
				Code:    "WEBHOOK_VERIFICATION_FAILED",
				Message: "Invalid webhook signature",
			}}, http.StatusUnauthorized)
			return
		}
	} else if h.adapter != nil {
		verificationRequest := r.Clone(r.Context())
		verificationRequest.Body = io.NopCloser(bytes.NewReader(body))
		if err := h.adapter.VerifyWebhook(verificationRequest); err != nil {
			observability.SecurityEvents.Inc("whatsapp_signature_invalid")
			writeJSON(w, ErrorResponse{Error: Error{
				Code:    "WEBHOOK_VERIFICATION_FAILED",
				Message: "Invalid webhook signature",
			}}, http.StatusUnauthorized)
			return
		}
	}

	if h.adapter == nil {
		writeJSON(w, ErrorResponse{Error: Error{
			Code:    "WEBHOOK_ADAPTER_UNAVAILABLE",
			Message: "WhatsApp adapter is not configured",
		}}, http.StatusInternalServerError)
		return
	}

	payload, err := h.adapter.ParsePayload(body)
	if err != nil {
		writeJSON(w, ErrorResponse{Error: Error{
			Code:    "WEBHOOK_PARSE_FAILED",
			Message: "Invalid webhook payload",
		}}, http.StatusBadRequest)
		return
	}

	if h.service == nil {
		writeJSON(w, ErrorResponse{Error: Error{
			Code:    "WEBHOOK_SERVICE_UNAVAILABLE",
			Message: "WhatsApp service is not configured",
		}}, http.StatusInternalServerError)
		return
	}

	// The provider stops waiting after a few seconds (Kapso: 10) and the message
	// is not processed a second time: finish and send the reply even then.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), webhookProcessingTimeout)
	defer cancel()

	responses := make([]*domain.ConversationResponse, 0)
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			group := &whatsappinfra.ProviderPayload{
				Entry: []whatsappinfra.ProviderEntry{
					{ID: entry.ID, Changes: []whatsappinfra.ProviderChange{change}},
				},
			}
			channel, senderPhone, conversationExternalID, wabaID, messages, err := h.adapter.ParseInbound(group)
			if err != nil {
				writeJSON(w, ErrorResponse{Error: Error{
					Code:    "WEBHOOK_PARSE_FAILED",
					Message: "Invalid webhook message",
				}}, http.StatusBadRequest)
				return
			}
			messages = freshMessages(messages, webhookClock().Unix())
			if len(messages) == 0 {
				continue
			}
			if h.queue != nil {
				if err := h.queue.Accept(ctx, wabaID, senderPhone, conversationExternalID, messages); err != nil {
					// Not stored: the provider must send it again.
					writeJSON(w, ErrorResponse{Error: Error{
						Code:    "WEBHOOK_NOT_STORED",
						Message: "The message could not be stored",
					}}, http.StatusInternalServerError)
					return
				}
				continue
			}

			response, err := h.service.ProcessWebhook(ctx, channel, senderPhone, conversationExternalID, wabaID, messages)
			if err != nil {
				writeJSON(w, ErrorResponse{Error: Error{
					Code:    "WEBHOOK_PROCESSING_FAILED",
					Message: "Webhook processing failed",
				}}, http.StatusInternalServerError)
				return
			}
			if response != nil {
				responses = append(responses, response)
			}
		}
	}

	if len(responses) == 0 {
		writeJSON(w, domain.NewConversationResponse("", "en"), http.StatusOK)
		return
	}

	writeJSON(w, aggregateConversationResponses(responses), http.StatusOK)
}

func aggregateConversationResponses(responses []*domain.ConversationResponse) *domain.ConversationResponse {
	if len(responses) == 1 {
		return responses[0]
	}

	aggregate := domain.NewConversationResponse("", responses[0].Language)
	for _, response := range responses {
		if aggregate.Language == "" && response.Language != "" {
			aggregate.Language = response.Language
		}
		if response.Text != "" {
			if aggregate.Text == "" {
				aggregate.Text = response.Text
			} else {
				aggregate.Text += " " + response.Text
			}
		}
		if response.StructuredContent != nil {
			aggregate.StructuredContent = response.StructuredContent
		}
		aggregate.Cards = append(aggregate.Cards, response.Cards...)
		aggregate.Actions = append(aggregate.Actions, response.Actions...)
		if aggregate.Confirmation == nil && response.Confirmation != nil {
			confirmation := *response.Confirmation
			aggregate.Confirmation = &confirmation
		}
		for key, value := range response.Metadata {
			if aggregate.Metadata == nil {
				aggregate.Metadata = make(map[string]interface{})
			}
			aggregate.Metadata[key] = value
		}
	}

	return aggregate
}

// VerifySubscriptionH answers Meta's webhook subscription handshake
// (GET ?hub.mode=subscribe&hub.verify_token=...&hub.challenge=...).
func VerifySubscriptionH(verifyToken string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if verifyToken == "" || q.Get("hub.mode") != "subscribe" ||
			subtle.ConstantTimeCompare([]byte(q.Get("hub.verify_token")), []byte(verifyToken)) != 1 {
			writeJSON(w, ErrorResponse{Error: Error{Code: "FORBIDDEN", Message: "Invalid verification request"}}, http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(q.Get("hub.challenge")))
	}
}
