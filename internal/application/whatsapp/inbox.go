package whatsapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

// Incoming messages are stored before the webhook is acknowledged, then handled
// here: one at a time per sender, in order, again after a failure or a restart.

// Delivery is what handling a stored message gave.
type Delivery struct {
	Reply string // domain.ReplySent, ReplyFailed or ReplyNone
	// Interrupted: an earlier try stopped after recording the message and before
	// recording its answer. It is not run again; the person was told to check.
	Interrupted bool
}

// Deliverer handles one stored message.
type Deliverer interface {
	Deliver(ctx context.Context, item domain.InboundItem) (Delivery, error)
	// GiveUp tells the sender their message could not be handled.
	GiveUp(ctx context.Context, item domain.InboundItem) error
}

// WorkerConfig configures a Worker. Zero values take the defaults.
type WorkerConfig struct {
	Inbox     domain.WhatsAppInbox
	Deliverer Deliverer
	Logger    zerolog.Logger
	// Workers handle different senders at the same time.
	Workers int
	// Poll is how often waiting messages are looked for when none is announced.
	Poll time.Duration
	// Timeout bounds the handling of one message; StaleAfter, longer, is when a
	// message left in handling is taken over.
	Timeout, StaleAfter time.Duration
	// Delays are the waits before each new try; after the last, the message is
	// set aside.
	Delays []time.Duration
	// Keep is how long handled messages are kept.
	Keep time.Duration
}

// Worker handles the messages of the inbox.
type Worker struct {
	cfg  WorkerConfig
	wake chan struct{}
}

// NewWorker creates a Worker.
func NewWorker(cfg WorkerConfig) *Worker {
	if cfg.Workers <= 0 {
		cfg.Workers = 4
	}
	if cfg.Poll <= 0 {
		cfg.Poll = 2 * time.Second
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 90 * time.Second
	}
	if cfg.StaleAfter <= cfg.Timeout {
		cfg.StaleAfter = 2 * cfg.Timeout
	}
	if cfg.Delays == nil {
		cfg.Delays = []time.Duration{5 * time.Second, 20 * time.Second, time.Minute}
	}
	if cfg.Keep <= 0 {
		cfg.Keep = 30 * 24 * time.Hour
	}
	return &Worker{cfg: cfg, wake: make(chan struct{}, 1)}
}

// Accept stores incoming messages and wakes a worker. Once it returns nil, the
// messages will be handled.
func (w *Worker) Accept(ctx context.Context, accountID, sender, conversationRef string, messages []domain.Message) error {
	items := make([]domain.InboundItem, 0, len(messages))
	for _, m := range messages {
		if accountID == "" || sender == "" || m.IdempotencyKey == "" {
			return fmt.Errorf("a message needs an account, a sender and an identifier")
		}
		items = append(items, domain.InboundItem{AccountExternalID: accountID, Sender: sender, ConversationRef: conversationRef, Message: m})
	}
	if _, err := w.cfg.Inbox.Enqueue(ctx, items); err != nil {
		return err
	}
	w.announce()
	return nil
}

func (w *Worker) announce() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run handles messages until ctx ends.
func (w *Worker) Run(ctx context.Context) {
	for i := 0; i < w.cfg.Workers; i++ {
		go func() {
			ticker := time.NewTicker(w.cfg.Poll)
			defer ticker.Stop()
			for ctx.Err() == nil {
				if w.Next(ctx) {
					w.announce() // more may be waiting: let another worker look too
					continue
				}
				select {
				case <-ctx.Done():
				case <-w.wake:
				case <-ticker.C:
				}
			}
		}()
	}
	clean := time.NewTicker(6 * time.Hour)
	defer clean.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-clean.C:
			if _, err := w.cfg.Inbox.Cleanup(ctx, w.cfg.Keep); err != nil {
				w.cfg.Logger.Warn().Err(err).Msg("WhatsApp inbox not cleaned")
			}
		}
	}
}

// Next handles one message due; false when there was none.
func (w *Worker) Next(ctx context.Context) bool {
	item, ok, err := w.cfg.Inbox.Claim(ctx, w.cfg.StaleAfter)
	if err != nil {
		w.cfg.Logger.Error().Err(err).Str("event", "whatsapp_inbox_unreadable").Msg("WhatsApp inbox not read")
		return false
	}
	if !ok {
		return false
	}
	// The handling and its record are finished even while the service stops.
	handling, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.cfg.Timeout)
	defer cancel()
	delivery, err := w.deliver(handling, item)
	record, done := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer done()

	log := w.cfg.Logger.With().Int64("inbox_id", item.ID).Int("attempt", item.Attempts).Str("message_id", item.Message.IdempotencyKey).Logger()
	switch {
	case err != nil && item.Attempts > len(w.cfg.Delays):
		log.Error().Err(err).Str("event", "whatsapp_message_dead").Msg("WhatsApp message set aside after every try")
		err = w.cfg.Inbox.Bury(record, item.ID, err.Error())
		if gerr := w.cfg.Deliverer.GiveUp(record, item); gerr != nil {
			log.Warn().Err(gerr).Msg("Sender not told")
		}
	case err != nil:
		log.Warn().Err(err).Str("event", "whatsapp_message_retry").Msg("WhatsApp message will be tried again")
		err = w.cfg.Inbox.Retry(record, item.ID, err.Error(), w.cfg.Delays[max(item.Attempts-1, 0)])
	case delivery.Interrupted:
		log.Error().Str("event", "whatsapp_message_interrupted").Msg("WhatsApp message handled partly before a stop: check it")
		err = w.cfg.Inbox.Bury(record, item.ID, "interrupted before its answer was recorded; not run again")
	default:
		if delivery.Reply == domain.ReplyFailed {
			log.Warn().Str("event", "whatsapp_reply_failed").Msg("WhatsApp reply not delivered")
		}
		err = w.cfg.Inbox.Complete(record, item.ID, delivery.Reply, "")
	}
	if err != nil {
		log.Error().Err(err).Msg("WhatsApp inbox not updated; the message will be taken again")
	}
	return true
}

func (w *Worker) deliver(ctx context.Context, item domain.InboundItem) (delivery Delivery, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("handling stopped: %v", p)
		}
	}()
	return w.cfg.Deliverer.Deliver(ctx, item)
}

// Deliver handles one stored message through the conversation.
func (b *Bridge) Deliver(ctx context.Context, item domain.InboundItem) (Delivery, error) {
	delivery := Delivery{Reply: domain.ReplyNone}
	_, err := b.handle(ctx, domain.ChannelWhatsApp, item.Sender, item.AccountExternalID, []domain.Message{item.Message},
		func(response *domain.ConversationResponse) *domain.ConversationResponse {
			if waiting, _ := response.Metadata["in_progress"].(bool); !waiting || item.Attempts < 2 {
				return response
			}
			delivery.Interrupted = true
			return interruptedResponse()
		},
		func(sendErr error) {
			delivery.Reply = domain.ReplySent
			if sendErr != nil {
				delivery.Reply = domain.ReplyFailed
			}
		})
	return delivery, err
}

// GiveUp tells the sender their message could not be handled.
func (b *Bridge) GiveUp(ctx context.Context, item domain.InboundItem) error {
	if b.sender == nil {
		return nil
	}
	phone := item.Sender
	if !strings.HasPrefix(phone, "+") {
		phone = "+" + phone
	}
	return b.sender.SendOutbound(ctx, phone, []whatsappinfra.OutboundMessage{{Type: "text", Text: interruptedResponse().Text}})
}

// interruptedResponse never claims an outcome: what was asked may or may not
// have been done.
func interruptedResponse() *domain.ConversationResponse {
	if strings.HasPrefix(strings.ToLower(conversation.DefaultLanguage), "fr") {
		return domain.NewConversationResponse("Désolé, je n’ai pas pu terminer le traitement de votre dernier message. Avant de refaire une commande ou un paiement, vérifiez vos achats sur trezutil.com.", "fr")
	}
	return domain.NewConversationResponse("Sorry, I couldn't finish handling your last message. Before ordering or paying again, check your purchases on trezutil.com.", "en")
}
