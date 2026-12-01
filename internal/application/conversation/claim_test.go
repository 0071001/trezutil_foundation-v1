package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/application/commerce"
	"github.com/trezutil/trezutil/internal/domain"
)

// claimRuntime keeps what it was asked to run.
type claimRuntime struct {
	mockRuntime
	asked []domain.CommerceAction
}

func (r *claimRuntime) Execute(ctx context.Context, action *domain.CommerceAction, actor domain.CommerceActor) (*commerce.ExecuteResult, error) {
	r.asked = append(r.asked, *action)
	return r.mockRuntime.Execute(ctx, action, actor)
}

const claimSender = "web-0b3f6a4e-claim-test-sender"

func claimFixture(blocked domain.CommerceActionType, blockedAt int64) (*ConversationProcessor, *claimRuntime, *mockContextStore, *domain.Conversation) {
	convs, contexts := &mockConvStore{}, &mockContextStore{}
	runtime := &claimRuntime{mockRuntime: *newMockRuntime()}
	conv := domain.NewConversation(domain.ChannelWeb, claimSender, "", "")
	_ = convs.Create(context.Background(), conv)
	if blocked != "" {
		action := domain.NewCommerceAction(blocked, domain.NewCommerceActor("guest:"+conv.ID, domain.ActorTypeGuest), conv.ID)
		_ = contexts.Save(context.Background(), conv.ID, domain.ConversationContext{Language: "fr", BlockedAction: action, BlockedAt: blockedAt})
	}
	p := NewConversationProcessor(ProcessorConfig{Logger: zerolog.Nop(), ConversationStore: convs, ContextStore: contexts, MessageStore: &mockMessageStore{}, Runtime: runtime})
	return p, runtime, contexts, conv
}

func claimBy(p *ConversationProcessor, user string) (*ClaimResult, error) {
	return p.ClaimConversation(context.Background(), &ClaimRequest{SenderExternalID: claimSender, Actor: domain.NewCommerceActor(user, domain.ActorTypeCustomer), Locale: "fr"})
}

// Signing in never changes anything by itself: a request that changes something without asking for a confirmation is
// not run, and an order goes to the runtime unconfirmed.
func TestClaim_SigningInRunsNothing(t *testing.T) {
	for _, action := range []domain.CommerceActionType{domain.ActionResumeListing} {
		p, runtime, contexts, conv := claimFixture(action, time.Now().Unix())
		result, err := claimBy(p, "user-1")
		if err != nil || result.Status != ClaimClaimed || result.Reply == nil || len(runtime.asked) != 0 {
			t.Fatalf("%s: %v %+v asked=%d", action, err, result, len(runtime.asked))
		}
		if cx := contexts.contexts[conv.ID]; cx.BlockedAction != nil || cx.PendingAction != nil {
			t.Fatalf("%s left something to run: %+v", action, cx)
		}
	}

	p, runtime, _, conv := claimFixture(domain.ActionCreateOrder, time.Now().Unix())
	runtime.results[domain.ActionCreateOrder] = &commerce.ExecuteResult{Status: domain.ActionResultRequiresConfirmation, MessageKey: "ACTION_REQUIRES_CONFIRMATION"}
	result, err := claimBy(p, "user-1")
	if err != nil || result.Reply == nil || !result.Reply.IsConfirmation {
		t.Fatalf("order: %v %+v", err, result)
	}
	if len(runtime.asked) != 1 || runtime.asked[0].IsConfirmed() || runtime.asked[0].Actor.ID != "user-1" || conv.CustomerID != "user-1" {
		t.Fatalf("asked unconfirmed, as the account: %+v", runtime.asked)
	}
	// Asked again: the same confirmation, without going to the runtime.
	token := result.Reply.Response.Confirmation.Details["confirmation_token"]
	again, err := claimBy(p, "user-1")
	if err != nil || again.Status != ClaimAlreadyOwned || again.Reply == nil || again.Reply.Response.Confirmation.Details["confirmation_token"] != token || len(runtime.asked) != 1 {
		t.Fatalf("again: %v %+v asked=%d", err, again, len(runtime.asked))
	}
	if !strings.Contains(again.Reply.Response.Text, "Je reprends") {
		t.Fatalf("text: %q", again.Reply.Response.Text)
	}
}

func TestClaim_AnOldRequestIsNotBroughtBack(t *testing.T) {
	p, runtime, _, _ := claimFixture(domain.ActionCreateOrder, time.Now().Add(-blockedActionLife-time.Minute).Unix())
	result, err := claimBy(p, "user-1")
	if err != nil || result.Status != ClaimClaimed || result.Reply != nil || len(runtime.asked) != 0 {
		t.Fatalf("%v %+v", err, result)
	}
}

func TestClaim_OwnershipAndProof(t *testing.T) {
	p, _, _, _ := claimFixture("", 0)
	if _, err := p.ClaimConversation(context.Background(), &ClaimRequest{SenderExternalID: claimSender, Actor: domain.NewCommerceActor("", domain.ActorTypeGuest)}); !errors.Is(err, domain.ErrConversationForbidden) {
		t.Fatalf("a visitor claims nothing: %v", err)
	}
	if _, err := p.ClaimConversation(context.Background(), &ClaimRequest{SenderExternalID: "web-1", Actor: domain.NewCommerceActor("u", domain.ActorTypeCustomer)}); !errors.Is(err, ErrConversationNotFound) {
		t.Fatalf("a short identity proves nothing: %v", err)
	}
	if _, err := claimBy(p, "user-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := claimBy(p, "user-2"); !errors.Is(err, domain.ErrConversationForbidden) {
		t.Fatalf("claimed twice: %v", err)
	}
}

// A visitor stopped at an order, then asking something else, is not brought back to the order.
func TestClaim_MovingOnForgetsTheStoppedRequest(t *testing.T) {
	p, runtime, contexts, conv := claimFixture(domain.ActionCreateOrder, time.Now().Unix())
	if _, err := p.ProcessMessage(context.Background(), &ProcessRequest{Channel: domain.ChannelWeb, SenderExternalID: claimSender, MessageText: "cherche un groupe électrogène", Actor: domain.NewCommerceActor("", domain.ActorTypeGuest)}); err != nil {
		t.Fatal(err)
	}
	if contexts.contexts[conv.ID].BlockedAction != nil {
		t.Fatal("the stopped order is still kept")
	}
	runtime.asked = nil
	result, err := claimBy(p, "user-1")
	if err != nil || result.Reply != nil || len(runtime.asked) != 0 {
		t.Fatalf("%v %+v", err, result)
	}
}

// A question left open by a visitor is theirs to answer once signed in, under their account.
func TestClaim_OpenQuestionFollowsTheAccount(t *testing.T) {
	p, _, contexts, conv := claimFixture("", 0)
	action := domain.NewCommerceAction(domain.ActionCheckAvailability, domain.NewCommerceActor("guest:"+conv.ID, domain.ActorTypeGuest), conv.ID)
	_ = contexts.Save(context.Background(), conv.ID, domain.ConversationContext{PendingAction: action, MissingParameters: []domain.MissingParameter{{Name: "start_at"}}})
	if _, err := claimBy(p, "user-1"); err != nil {
		t.Fatal(err)
	}
	cx := contexts.contexts[conv.ID]
	if cx.PendingAction == nil || cx.PendingAction.Actor.ID != "user-1" || len(cx.MissingParameters) != 1 {
		t.Fatalf("context: %+v", cx)
	}
}
