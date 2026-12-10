package whatsapp

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/application/conversation"
	"github.com/trezutil/trezutil/internal/application/identity"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
	"github.com/trezutil/trezutil/packages/common"
)

// InboundProcessor is the channel-neutral conversation engine.
type InboundProcessor interface {
	ProcessMessage(ctx context.Context, req *conversation.ProcessRequest) (*conversation.ProcessResult, error)
}

// OutboundSender delivers replies to a WhatsApp user.
type OutboundSender interface {
	SendOutbound(ctx context.Context, to string, messages []whatsappinfra.OutboundMessage) error
}

// Bridge connects the WhatsApp webhook to the ConversationProcessor, so
// WhatsApp is only a channel: intent resolution, confirmations, context,
// idempotency and commerce execution are shared with the web.
//
//	Webhook -> HMAC -> channel account (tenant) -> user (auto-provisioned from
//	the Meta-verified sender phone) -> ConversationProcessor -> reply sender
type Bridge struct {
	adapter         *whatsappinfra.Adapter
	channelAccounts domain.ChannelAccountRepository
	users           domain.UserRepository
	events          domain.WebhookEventStore
	processor       InboundProcessor
	sender          OutboundSender
	media           domain.ListingMediaRepository
	webURL          string
	payments        domain.ChatPaymentGateway
	notices         domain.PaymentNoticeStore
	// Set by WithNegotiations.
	negotiations       NegotiationReader
	negotiationNotices domain.NegotiationNoticeStore
	deliveryNotices    DeliveryNotices
	foodNotices        FoodNotices
	sellerNotices      SellerNotices
	mediaFetcher       MediaFetcher
	templateSender     TemplateSender
	templateName       string
	templateLang       string
	photoKeeper        PhotoKeeper
	failedNotices      map[string]int
	limit, warnings    *common.WindowLimiter
	watchInterval      time.Duration
	watchLength        time.Duration
	logger             zerolog.Logger
}

// BridgeConfig configures a Bridge.
type BridgeConfig struct {
	Adapter         *whatsappinfra.Adapter
	ChannelAccounts domain.ChannelAccountRepository
	Users           domain.UserRepository
	Events          domain.WebhookEventStore
	Processor       InboundProcessor
	// Sender is optional; without it replies are only returned in the HTTP
	// response (useful for tests, not delivered to users).
	Sender OutboundSender
	// Media is optional; with it a listing is shown with its photo.
	Media domain.ListingMediaRepository
	// WebURL is the public site, e.g. https://trezutil.com; with it a new order
	// comes with the page where it is paid.
	WebURL string
	// Payments, when set, is read to report how a payment asked for in the chat
	// ended.
	Payments domain.ChatPaymentGateway
	// Notices, when set, keeps the payments still to be reported, so that a restart does not forget them.
	Notices domain.PaymentNoticeStore
	// SenderLimit, when positive, is how many messages one person is answered in ten minutes: each may call a paid
	// model.
	SenderLimit int
	Logger      zerolog.Logger
}

// NewBridge creates a Bridge.
func NewBridge(cfg BridgeConfig) *Bridge {
	b := &Bridge{
		adapter:         cfg.Adapter,
		channelAccounts: cfg.ChannelAccounts,
		users:           cfg.Users,
		events:          cfg.Events,
		processor:       cfg.Processor,
		sender:          cfg.Sender,
		media:           cfg.Media,
		webURL:          strings.TrimRight(cfg.WebURL, "/"),
		payments:        cfg.Payments,
		notices:         cfg.Notices,
		watchInterval:   defaultWatchInterval,
		watchLength:     defaultWatchLength,
		logger:          cfg.Logger,
	}
	if cfg.SenderLimit > 0 {
		b.limit = common.NewWindowLimiter(cfg.SenderLimit, senderWindow)
		b.warnings = common.NewWindowLimiter(1, senderWindow)
	}
	return b
}

// senderWindow is the period SenderLimit counts over.
const senderWindow = 10 * time.Minute

// tooMany reports whether a person has sent more than is answered, with the reply that says so, given once per period.
func (b *Bridge) tooMany(userID string) (bool, *domain.ConversationResponse) {
	if b.limit == nil || b.limit.Allow(userID) {
		return false, nil
	}
	b.logger.Warn().Str("event", "whatsapp_sender_limited").Str("user_id", userID).Msg("WhatsApp message not handled: too many from this sender")
	if !b.warnings.Allow(userID) {
		return true, nil
	}
	return true, domain.NewConversationResponse("Vous avez envoyé beaucoup de messages en peu de temps. Rien n’a été modifié ; réessayez dans quelques minutes.", "fr")
}

// VerifyWebhook checks the webhook's HMAC signature (Meta or Kapso).
func (b *Bridge) VerifyWebhook(body []byte, signature string) error {
	if b.adapter == nil {
		return fmt.Errorf("webhook adapter not configured")
	}
	return b.adapter.VerifyWebhookSignature(body, signature)
}

// ProcessWebhook handles the messages of one webhook change.
func (b *Bridge) ProcessWebhook(
	ctx context.Context,
	channel domain.Channel,
	senderPhone string,
	_ string,
	wabaID string,
	messages []domain.Message,
) (*domain.ConversationResponse, error) {
	return b.handle(ctx, channel, senderPhone, wabaID, messages, nil, nil)
}

// handle answers messages. rewrite, when set, may replace an answer before it is
// sent; delivered, when set, learns whether sending it worked. A message counts
// as processed only after its answer was sent, so a stop in between sends it
// again rather than losing it (nothing is executed twice: the stored answer is
// replayed).
func (b *Bridge) handle(
	ctx context.Context,
	channel domain.Channel,
	senderPhone string,
	wabaID string,
	messages []domain.Message,
	rewrite func(*domain.ConversationResponse) *domain.ConversationResponse,
	delivered func(error),
) (*domain.ConversationResponse, error) {
	if wabaID == "" {
		return nil, fmt.Errorf("WhatsApp Business Account ID required for tenant resolution")
	}
	account, err := b.channelAccounts.FindByChannelExternalID(ctx, channel, wabaID)
	if err != nil || account == nil {
		return nil, fmt.Errorf("channel account not configured for WABA ID %s", wabaID)
	}

	// wa_id is the sender's number without "+"; Meta has verified it.
	phone := senderPhone
	if phone != "" && !strings.HasPrefix(phone, "+") {
		phone = "+" + phone
	}
	user, err := identity.FindOrCreateVerifiedUser(ctx, b.users, phone, time.Now().Unix())
	if err != nil {
		return nil, fmt.Errorf("resolve sender: %w", err)
	}

	var last *domain.ConversationResponse
	for _, msg := range messages {
		if msg.IdempotencyKey != "" && b.events != nil {
			claimed, err := b.events.TryClaim(ctx, channel, msg.IdempotencyKey)
			if err != nil {
				return nil, err
			}
			if !claimed {
				continue // redelivery of an already processed message
			}
		}

		// A photo from a seller: kept by Trezutil, then handled as a line of the offer being prepared.
		if msg.Type == domain.MessageTypeImage && b.photoKeeper != nil && b.mediaFetcher != nil && msg.Content != nil {
			id, _ := msg.Content.Data["media_id"].(string)
			var address string
			if len(msg.Content.MediaURLs) > 0 {
				address = msg.Content.MediaURLs[0]
			}
			caption := msg.Content.Text
			if data, err := b.mediaFetcher.FetchMedia(ctx, id, address); err != nil {
				b.logger.Warn().Err(err).Msg("WhatsApp photo not downloaded")
				msg.Type, msg.Content.Text = domain.MessageTypeText, PhotoFailedText
			} else if saved, err := b.photoKeeper.SavePhoto(ctx, user.ID, data); err != nil {
				b.logger.Warn().Err(err).Msg("WhatsApp photo not kept")
				msg.Type, msg.Content.Text = domain.MessageTypeText, PhotoFailedText
			} else {
				msg.Type, msg.Content.Text = domain.MessageTypeText, conversation.PhotoPrefix+saved+" "+caption
			}
		}

		// A shared location is a message for the delivery chat: it says where a buyer or a courier is.
		if msg.Type == domain.MessageTypeLocation && msg.Content != nil {
			lat, okLat := msg.Content.Data["latitude"].(float64)
			lng, okLng := msg.Content.Data["longitude"].(float64)
			if okLat && okLng {
				msg.Type = domain.MessageTypeText
				msg.Content.Text = fmt.Sprintf("%s%.6f %.6f", conversation.LocationPrefix, lat, lng)
			}
		}

		var response *domain.ConversationResponse
		if limited, notice := b.tooMany(user.ID); limited {
			response = notice
		} else if msg.Type != domain.MessageTypeText || msg.Content == nil || strings.TrimSpace(msg.Content.Text) == "" {
			response = textOnlyResponse()
		} else {
			answersAction, _ := msg.Content.Data[whatsappinfra.AnswersActionKey].(string)
			result, err := b.processor.ProcessMessage(ctx, &conversation.ProcessRequest{
				Channel:               channel,
				SenderID:              user.ID,
				SenderExternalID:      wabaID + ":" + user.Phone,
				MessageText:           msg.Content.Text,
				MessageExternalRef:    msg.ExternalRef,
				MessageIdempotencyKey: msg.IdempotencyKey,
				Locale:                msg.Language,
				TenantID:              account.OrganizationID,
				Actor:                 domain.NewCommerceActor(user.ID, domain.ActorTypeCustomer),
				AnswersActionID:       answersAction,
			})
			if err != nil {
				if msg.IdempotencyKey != "" && b.events != nil {
					_ = b.events.MarkFailed(ctx, channel, msg.IdempotencyKey, err.Error())
				}
				return nil, err
			}
			response = result.Response
			b.addPaymentLink(response)
		}

		if rewrite != nil && response != nil {
			response = rewrite(response)
		}
		watch, watched := watchedPayment(response)
		followed, following := watchedNegotiation(response)
		b.stopAlerts(context.WithoutCancel(ctx), response)
		if b.sender != nil && response != nil {
			err := b.sender.SendOutbound(ctx, user.Phone, replyMessages(response, b.photos(ctx, response)))
			if err != nil {
				// The message is processed; a delivery failure must not cause
				// it to be executed again.
				b.logger.Warn().Err(err).Str("user_id", user.ID).Msg("WhatsApp reply delivery failed")
			}
			if delivered != nil {
				delivered(err)
			}
		}
		if msg.IdempotencyKey != "" && b.events != nil {
			_ = b.events.MarkProcessed(ctx, channel, msg.IdempotencyKey)
		}
		if following {
			b.followNegotiation(context.WithoutCancel(ctx), followed, user.Phone)
		}
		if watched && b.payments != nil && b.sender != nil {
			b.follow(context.WithoutCancel(ctx), watch, user.Phone)
		}
		last = response
	}
	return last, nil
}

// textOnlyResponse answers what cannot be read yet, in the platform's language.
func textOnlyResponse() *domain.ConversationResponse {
	if strings.HasPrefix(strings.ToLower(conversation.DefaultLanguage), "fr") {
		return domain.NewConversationResponse("Pour l'instant, je lis seulement les messages écrits. Dites-moi ce que vous cherchez !", "fr")
	}
	return domain.NewConversationResponse("For now I can read text messages only. Tell me what you're looking for!", "en")
}
