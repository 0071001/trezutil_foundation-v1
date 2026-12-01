package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strconv"
	"time"

	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// MessageStatusSink learns what became of messages Trezutil sent (identity.DeliveryTracker).
type MessageStatusSink interface {
	MessageStatus(ctx context.Context, messageID, status, errorCode string)
}

// statusTimeout bounds the recording of one webhook's statuses.
const statusTimeout = 10 * time.Second

// WithDeliveryStatuses hands the delivery statuses of a signed webhook to sink, then passes the request, body intact,
// to the webhook itself, whose answer it does not change. An unsigned or unreadable request records nothing: the
// webhook refuses it as before.
func WithDeliveryStatuses(adapter *whatsappinfra.Adapter, sink MessageStatusSink, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeJSON(w, ErrorResponse{Error: Error{Code: "WEBHOOK_READ_FAILED", Message: "Failed to read webhook body"}}, http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if adapter.VerifyWebhookSignature(body, whatsappinfra.SignatureFromHeader(r.Header)) == nil {
			if payload, err := adapter.ParsePayload(body); err == nil {
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), statusTimeout)
				forwardStatuses(ctx, sink, payload)
				cancel()
			}
		}
		next(w, r)
	}
}

func forwardStatuses(ctx context.Context, sink MessageStatusSink, payload *whatsappinfra.ProviderPayload) {
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			for _, s := range change.Value.Statuses {
				code := ""
				if len(s.Errors) > 0 && s.Errors[0].Code != 0 {
					code = strconv.Itoa(s.Errors[0].Code)
				}
				sink.MessageStatus(ctx, s.ID, s.Status, code)
			}
		}
	}
}
