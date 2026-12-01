package conversation

import (
	"context"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/application/commerce"
	"github.com/trezutil/trezutil/internal/domain"
)

// Continuity across sign-in. A visitor's web conversation belongs to nobody until they sign in; it is then attached to
// their account, with its messages and its context, and the request that needed an account is put in front of them
// again.
//
// What proves a visitor's conversation is theirs is its channel identity (sender_external_id): a random value their
// browser made and only ever sent with their messages. A conversation id alone attaches nothing. The attachment is
// atomic and final: a conversation that has an owner never changes hands.
//
// Signing in never runs anything. A request that spends, orders or books comes back as the usual confirmation, to be
// approved; nothing is confirmed on the person's behalf.

const (
	// minClaimSecretLength refuses channel identities too short to be a secret.
	minClaimSecretLength = 20
	// blockedActionLife is how long a request stopped for sign-in is still offered afterwards.
	blockedActionLife = 30 * time.Minute
	// resumedKey marks a confirmation put back after sign-in, so asking again gives the same one.
	resumedKey = "resumed_after_sign_in"
)

// The outcomes of a claim.
const (
	ClaimClaimed      = "claimed"       // the visitor's conversation now belongs to the account
	ClaimAlreadyOwned = "already_owned" // it already did
)

// ClaimRequest asks to attach a visitor's web conversation to the signed-in account.
type ClaimRequest struct {
	// SenderExternalID is the thread's channel identity, kept by the browser that wrote the messages.
	SenderExternalID string
	// ConversationID, when given, must be the conversation that identity opens.
	ConversationID string
	Actor          domain.CommerceActor
	Locale         string
}

// ClaimResult says what happened; Reply, when set, is the interrupted request put back to the person.
type ClaimResult struct {
	ConversationID string
	Status         string
	Reply          *ProcessResult
}

// ClaimConversation attaches a visitor's web conversation to the caller (idempotent for its owner) and puts back the
// request that sign-in interrupted. ErrConversationNotFound: no such conversation; domain.ErrConversationForbidden:
// it belongs to someone else.
func (p *ConversationProcessor) ClaimConversation(ctx context.Context, req *ClaimRequest) (*ClaimResult, error) {
	if req == nil || !req.Actor.IsAuthenticated() {
		return nil, domain.ErrConversationForbidden
	}
	sender := strings.TrimSpace(req.SenderExternalID)
	if len(sender) < minClaimSecretLength {
		return nil, ErrConversationNotFound
	}
	// Only the web is claimed this way: on WhatsApp the channel identity is a phone number, which is no secret.
	conv, err := p.convStore.FindByChannelExternalID(ctx, domain.ChannelWeb, sender)
	if err != nil {
		return nil, err
	}
	// A conversation opened without a channel identity carries its own id there: knowing the id proves nothing.
	if conv == nil || conv.ExternalID == conv.ID || (req.ConversationID != "" && conv.ID != req.ConversationID) {
		return nil, ErrConversationNotFound
	}
	result := &ClaimResult{ConversationID: conv.ID, Status: ClaimAlreadyOwned}
	switch conv.CustomerID {
	case req.Actor.ID:
	case "":
		claimed, err := p.claim(ctx, conv, req.Actor)
		if err != nil {
			return nil, err
		}
		if claimed {
			result.Status = ClaimClaimed
		}
	default:
		return nil, domain.ErrConversationForbidden
	}
	reply, err := p.resumeAfterSignIn(ctx, conv, req.Actor, req.Locale)
	if err != nil {
		return nil, err
	}
	result.Reply = reply
	return result, nil
}

// claim gives a visitor's conversation to actor. It reports whether this call attached it; a conversation someone else
// took first is domain.ErrConversationForbidden.
func (p *ConversationProcessor) claim(ctx context.Context, conv *domain.Conversation, actor domain.CommerceActor) (bool, error) {
	now := time.Now().Unix()
	if claimer, ok := p.convStore.(domain.ConversationClaimer); ok {
		claimed, err := claimer.ClaimGuest(ctx, conv.ID, actor.ID, now)
		if err != nil {
			return false, err
		}
		if !claimed {
			current, err := p.convStore.FindByID(ctx, conv.ID)
			if err != nil {
				return false, err
			}
			if current == nil || current.CustomerID != actor.ID {
				return false, domain.ErrConversationForbidden
			}
			conv.CustomerID = actor.ID
			return false, nil
		}
		conv.CustomerID, conv.UpdatedAt = actor.ID, now
	} else {
		conv.CustomerID, conv.UpdatedAt = actor.ID, now
		if err := p.convStore.Update(ctx, conv); err != nil {
			return false, err
		}
	}
	p.adoptGuestContext(ctx, conv, actor)
	return true, nil
}

// adoptGuestContext makes what the visitor was in the middle of theirs under their account: an open question keeps its
// action, now in their name. A confirmation a visitor could not have been asked is dropped rather than carried over.
func (p *ConversationProcessor) adoptGuestContext(ctx context.Context, conv *domain.Conversation, actor domain.CommerceActor) {
	if p.contextStore == nil {
		return
	}
	cx, err := p.contextStore.Load(ctx, conv.ID)
	if err != nil || cx == nil {
		return
	}
	guest := "guest:" + conv.ID
	changed := false
	if cx.PendingAction != nil && cx.PendingAction.Actor.ID == guest {
		if cx.HasPendingConfirmation() {
			cx.PendingAction, cx.ConfirmationState = nil, domain.ConfirmationFlowState{}
		} else {
			cx.PendingAction.Actor = actor
		}
		changed = true
	}
	if cx.BlockedAction != nil && cx.BlockedAction.Actor.ID == guest {
		cx.BlockedAction.Actor = actor
		changed = true
	}
	if changed {
		if err := p.contextStore.Save(ctx, conv.ID, *cx); err != nil {
			p.logger.Warn().Err(err).Str("conversation_id", conv.ID).Msg("Guest context not attached to the account")
		}
	}
}

// resumeAfterSignIn puts back the request that needed an account. It asks for the confirmation (or the missing detail)
// exactly as if the person had just asked while signed in; it never confirms anything. nil: there is nothing to put
// back.
func (p *ConversationProcessor) resumeAfterSignIn(ctx context.Context, conv *domain.Conversation, actor domain.CommerceActor, locale string) (*ProcessResult, error) {
	cx, err := p.loadContext(ctx, conv.ID)
	if err != nil || cx == nil {
		return nil, nil // no context was ever kept for it
	}
	cx.Language = resolveLanguage(locale, cx.Language)

	// Asked again (the first answer was lost): the same open confirmation, nothing new.
	if cx.HasPendingConfirmation() {
		if cx.ConfirmationState.Details[resumedKey] != true || cx.PendingAction == nil ||
			cx.PendingAction.Actor.ID != actor.ID || p.confirmationExpired(cx) {
			return nil, nil
		}
		resp := p.buildConfirmationResponse(cx.PendingAction, &commerce.ExecuteResult{MessageKey: cx.ConfirmationState.Summary}, cx.Language)
		if summary := orderSummary(cx.PendingAction, cx); summary != "" {
			resp.Text += "\n" + summary
		}
		resp.Text = resumedText(cx.Language) + "\n" + resp.Text
		if resp.Confirmation != nil {
			resp.Confirmation.Details["confirmation_token"] = cx.ConfirmationState.ConfirmationToken
		}
		return &ProcessResult{ConversationID: conv.ID, Response: resp, RequiresUserInput: true, IsConfirmation: true}, nil
	}

	action := cx.BlockedAction
	if action == nil {
		return nil, nil
	}
	stale := time.Now().Unix()-cx.BlockedAt > int64(blockedActionLife/time.Second)
	cx.BlockedAction, cx.BlockedAt = nil, 0
	if stale || cx.HasMissingParameters() {
		_ = p.saveContext(ctx, conv.ID, cx)
		return nil, nil
	}
	action.Actor = actor
	action.ConfirmationState, action.ConfirmationData = domain.ConfirmationPending, nil

	var result *ProcessResult
	needsConfirmation, _ := commerce.NewDefaultConfirmationPolicy().RequiresConfirmation(ctx, action)
	switch {
	case needsConfirmation, action.ActionType == domain.ActionGetOrder, action.ActionType == domain.ActionGetReservation:
		// An unconfirmed action that needs a confirmation only comes back as the question; the others here read.
		result, err = p.executeAction(ctx, conv, cx, action, actor)
		if err != nil {
			return nil, err
		}
		if result.IsConfirmation && cx.ConfirmationState.Details != nil {
			cx.ConfirmationState.Details[resumedKey] = true
			_ = p.saveContext(ctx, conv.ID, cx)
		}
	default:
		// Anything else that changes something waits for the person to ask again.
		_ = p.saveContext(ctx, conv.ID, cx)
		result = &ProcessResult{ConversationID: conv.ID, Response: domain.NewConversationResponse(tr(cx.Language,
			"Nothing was changed: tell me again what you want me to do.",
			"Rien n’a été modifié : dites-moi à nouveau ce que vous voulez que je fasse."), cx.Language)}
	}
	if result.Response != nil {
		result.Response.Text = resumedText(cx.Language) + "\n" + result.Response.Text
	}
	p.persistReply(context.WithoutCancel(ctx), conv, "resume:"+action.ActionID, result)
	return result, nil
}

func resumedText(lang string) string {
	return tr(lang, "You're signed in. Picking up where we stopped.", "Vous êtes connecté. Je reprends là où nous en étions.")
}
