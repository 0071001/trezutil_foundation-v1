package conversation

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeHistory struct {
	items []domain.ConversationHistoryItem
}

func (h fakeHistory) ListByCustomer(_ context.Context, _ string, channel domain.Channel, _ int) ([]domain.ConversationHistoryItem, error) {
	var out []domain.ConversationHistoryItem
	for _, i := range h.items {
		if i.Channel == channel {
			out = append(out, i)
		}
	}
	return out, nil
}

type sessionChat struct {
	p        *ConversationProcessor
	convs    *mockConvStore
	contexts *mockContextStore
	thread   *domain.Conversation
}

func newSessionChat(history fakeHistory) *sessionChat {
	convs, contexts := &mockConvStore{conversations: map[string]*domain.Conversation{}}, &mockContextStore{contexts: map[string]domain.ConversationContext{}}
	thread := domain.NewConversation(domain.ChannelWhatsApp, "number:+243810000000", "user-1", "org-1")
	_ = convs.Create(context.Background(), thread)
	return &sessionChat{convs: convs, contexts: contexts, thread: thread,
		p: NewConversationProcessor(ProcessorConfig{Logger: zerolog.Nop(), ConversationStore: convs, ContextStore: contexts, History: history})}
}

func (c *sessionChat) send(text string) (*domain.Conversation, *ProcessResult, string) {
	return c.p.session(context.Background(), c.thread, &ProcessRequest{
		Channel: domain.ChannelWhatsApp, MessageText: text, TenantID: "org-1", Locale: "fr",
		Actor: domain.NewCommerceActor("user-1", domain.ActorTypeCustomer)})
}

func (c *sessionChat) silentFor(conversationID string, d time.Duration) {
	cx := c.contexts.contexts[conversationID]
	cx.LastActivityAt = time.Now().Add(-d).Unix()
	c.contexts.contexts[conversationID] = cx
}

func commands(r *ProcessResult) string {
	menu, ok := r.Response.Metadata[MenuKey].(Menu)
	if !ok {
		return ""
	}
	var out []string
	for _, s := range menu.Sections {
		for _, i := range s.Items {
			out = append(out, i.Command)
		}
	}
	return strings.Join(out, " ")
}

const welcomeCommands = "/accueil:supplier /accueil:buy /accueil:compare /accueil:event /nouvelle /historique"

func TestSessions_Welcome(t *testing.T) {
	c := newSessionChat(fakeHistory{})
	// A first greeting is welcomed, as on the web.
	_, reply, _ := c.send("Bonjour !")
	if reply == nil || !strings.Contains(reply.Response.Text, "acheter, vendre ou faire réaliser") || commands(reply) != welcomeCommands {
		t.Fatalf("welcome: %+v", reply)
	}
	// Soon after, a greeting is just part of the conversation.
	if _, reply, line := c.send("bonjour"); reply != nil || line != "" {
		t.Fatalf("no welcome again within two hours: %+v %q", reply, line)
	}
	c.silentFor(c.thread.ID, 3*time.Hour)
	if _, reply, _ := c.send("salut"); reply == nil || commands(reply) != welcomeCommands {
		t.Fatalf("after two hours: %+v", reply)
	}
	// Coming back with a request: it is answered, with the way to the menu; the old question is dropped.
	cx := c.contexts.contexts[c.thread.ID]
	cx.MissingParameters = []domain.MissingParameter{{Name: "quantity"}}
	c.contexts.contexts[c.thread.ID] = cx
	c.silentFor(c.thread.ID, 3*time.Hour)
	_, reply, line := c.send("je cherche un hôtel")
	if reply != nil || !strings.Contains(line, "menu") || len(c.contexts.contexts[c.thread.ID].MissingParameters) != 0 {
		t.Fatalf("a request is answered: %+v %q", reply, line)
	}
	// A starting point asks for what it needs, and the answer is searched.
	_, reply, _ = c.send("/accueil:buy")
	got := c.contexts.contexts[c.thread.ID]
	if reply == nil || reply.Response.Text != "Que souhaitez-vous acheter ?" || len(got.MissingParameters) != 1 || got.MissingParameters[0].Name != "text" {
		t.Fatalf("starter: %+v %+v", reply, got.MissingParameters)
	}
}

func TestSessions_NewAndResume(t *testing.T) {
	c := newSessionChat(fakeHistory{})
	created, reply, _ := c.send("nouvelle conversation")
	if reply == nil || created.ID == c.thread.ID || created.CustomerID != "user-1" || !strings.HasPrefix(created.ExternalID, c.thread.ExternalID+"#") {
		t.Fatalf("new conversation: %+v %+v", created, reply)
	}
	if active, _, _ := c.send("je cherche un hôtel"); active.ID != created.ID {
		t.Fatalf("the new conversation goes on, got %s", active.ID)
	}
	web := domain.NewConversation(domain.ChannelWeb, "web-1", "user-1", "org-1")
	other := domain.NewConversation(domain.ChannelWeb, "web-2", "someone-else", "org-1")
	_ = c.convs.Create(context.Background(), web)
	_ = c.convs.Create(context.Background(), other)
	c.p.history = fakeHistory{items: []domain.ConversationHistoryItem{
		{ID: web.ID, Channel: domain.ChannelWeb, Title: "Un traiteur pour 50 personnes à Gombe", LastActivityAt: time.Now().Unix()},
		{ID: "archived", Channel: domain.ChannelWeb, Title: "Ancienne", Archived: true},
		{ID: "greeting", Channel: domain.ChannelWhatsApp, Title: "bonjour"},
		{ID: created.ID, Channel: domain.ChannelWhatsApp, Title: "La conversation en cours"},
	}}
	_, reply, _ = c.send("mes conversations")
	if got, want := commands(reply), "/reprendre:"+web.ID+" /nouvelle"; got != want {
		t.Fatalf("listed %q, want %q", got, want)
	}
	// Someone else's conversation is not found.
	if active, reply, _ := c.send("/reprendre:" + other.ID); active.ID != created.ID || !strings.Contains(reply.Response.Text, "ne retrouve pas") {
		t.Fatalf("another person's conversation: %+v", reply)
	}
	if active, reply, _ := c.send("/reprendre:" + web.ID); active.ID != web.ID || !strings.Contains(reply.Response.Text, "reprenez") {
		t.Fatalf("resume: %+v", reply)
	}
	if active, _, _ := c.send("je cherche un traiteur"); active.ID != web.ID {
		t.Fatalf("the resumed conversation goes on, got %s", active.ID)
	}
	// Back to the thread's own conversation.
	c.send("/reprendre:" + c.thread.ID)
	if got := c.contexts.contexts[c.thread.ID].ActiveConversationID; got != "" {
		t.Errorf("the thread's own conversation needs no pointer, got %q", got)
	}
}

func TestSessions_WebUntouched(t *testing.T) {
	c := newSessionChat(fakeHistory{})
	if c.p.hasSessions(&ProcessRequest{Channel: domain.ChannelWeb, Actor: domain.NewCommerceActor("user-1", domain.ActorTypeCustomer)}) {
		t.Error("the web has its own welcome and history")
	}
}
