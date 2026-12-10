package conversation

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/domain"
)

type seesA struct {
	words string
	err   error
}

func (s seesA) Describe(context.Context, string) (string, error) { return s.words, s.err }

// photoTalk returns what the publishing chat answers (nil when it leaves the message to the normal pipeline) and the
// text the pipeline would then receive.
func photoTalk(t *testing.T, desk *fakePublisher, describer PhotoDescriber) (*domain.ConversationContext, func(string) (*domain.ConversationResponse, string)) {
	t.Helper()
	p := NewConversationProcessor(ProcessorConfig{}).WithPublishing(desk)
	if describer != nil {
		p = p.WithPhotoDescriber(describer)
	}
	cx := &domain.ConversationContext{Language: "fr"}
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	return cx, func(text string) (*domain.ConversationResponse, string) {
		req := &ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor("u1", domain.ActorTypeCustomer)}
		r, handled := p.publishChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, cx, req)
		if !handled {
			return nil, req.MessageText
		}
		return r.Response, req.MessageText
	}
}

const aPhoto = PhotoPrefix + "https://trezutil.test/api/v1/listing-images/i1"

func asked(r *domain.ConversationResponse) bool {
	return r != nil && strings.Contains(r.Text, "1. Publier un article") && strings.Contains(r.Text, "2. Rechercher par photo")
}

func TestABarePhotoAsksPublishOrSearch(t *testing.T) {
	desk := &fakePublisher{cats: categories()}
	cx, say := photoTalk(t, desk, nil)
	r, _ := say(aPhoto)
	if !asked(r) {
		t.Fatalf("expected the question: %v", r)
	}
	if got, _ := r.Metadata["suggestions"].([]string); len(got) != 2 {
		t.Fatalf("two quick answers expected: %v", r.Metadata["suggestions"])
	}
	if cx.Publishing == nil || cx.Publishing.Step != pubChoose || len(cx.Publishing.Photos) != 1 {
		t.Fatalf("the photo must wait: %+v", cx.Publishing)
	}
	// Something unrelated passes through, and the photo still waits.
	if r, _ := say("où est ma livraison ?"); r != nil {
		t.Fatalf("an unrelated question was captured: %v", r.Text)
	}
	if cx.Publishing == nil {
		t.Fatal("the photo was lost")
	}
}

func TestAnswerOnePublishesStepByStep(t *testing.T) {
	desk := &fakePublisher{cats: categories()}
	cx, say := photoTalk(t, desk, nil)
	say(aPhoto)
	r, _ := say("1")
	if r == nil || !strings.Contains(r.Text, "Comment s’appelle-t-il") {
		t.Fatalf("selling asks the name: %v", r)
	}
	say("Téléphone Samsung A15")
	r, _ = say("150 $")
	if r == nil || !strings.Contains(r.Text, "Publier cette offre") || !strings.Contains(r.Text, "Photos : 1") {
		t.Fatalf("summary with the photo: %v", r)
	}
	say("oui")
	if len(desk.published) != 1 || len(desk.published[0].Photos) != 1 || cx.Publishing != nil {
		t.Fatalf("published once with its photo: %+v", desk.published)
	}
}

func TestSellingWithoutABusinessExplainsHowToRegister(t *testing.T) {
	desk := &fakePublisher{err: publishing.ErrNotSupplier}
	cx, say := photoTalk(t, desk, nil)
	if r, _ := say(aPhoto); !asked(r) {
		t.Fatalf("anyone may send a photo: they are asked first: %v", r)
	}
	r, _ := say("publier")
	if r == nil || !strings.Contains(r.Text, "inscrivez votre entreprise") || cx.Publishing != nil {
		t.Fatalf("register: %v", r)
	}
}

func TestAnswerTwoSearches(t *testing.T) {
	// Without a way to see the photo, Trezutil asks for words, then searches with them.
	desk := &fakePublisher{err: publishing.ErrNotSupplier}
	cx, say := photoTalk(t, desk, nil)
	say(aPhoto)
	r, _ := say("2")
	if r == nil || !strings.Contains(r.Text, "Dites-moi en quelques mots") {
		t.Fatalf("describe: %v", r)
	}
	if r, text := say("sac d’école rouge"); r != nil || text != "je cherche sac d’école rouge" {
		t.Fatalf("the words must become a search: %v %q", r, text)
	}
	if cx.Publishing != nil {
		t.Fatal("the photo exchange is over")
	}

	// With a describer, the search starts at once.
	_, say = photoTalk(t, desk, seesA{words: "casserole en inox"})
	say(aPhoto)
	if r, text := say("rechercher"); r != nil || text != "je cherche casserole inox" && text != "je cherche casserole en inox" {
		t.Fatalf("described search: %v %q", r, text)
	}

	// A describer that fails falls back to asking.
	_, say = photoTalk(t, desk, seesA{err: errors.New("no credit")})
	say(aPhoto)
	if r, _ := say("2"); r == nil || !strings.Contains(r.Text, "Dites-moi") {
		t.Fatalf("fallback: %v", r)
	}
}

func TestACaptionThatSaysItIsTakenAtItsWord(t *testing.T) {
	cement := &fakePublisher{cats: []domain.Category{{ID: "c-bat", Name: "Ciment et béton"}}}
	desk := &fakePublisher{cats: categories()}
	_, say := photoTalk(t, desk, nil)
	if r, text := say(aPhoto + " vous avez ce frigo ?"); r != nil || text != "je cherche frigo" {
		t.Fatalf("a question about the photo is a search: %v %q", r, text)
	}
	_, say = photoTalk(t, cement, nil)
	if r, _ := say(aPhoto + " Ciment Lafarge 12 $ stock 40"); r == nil || asked(r) || !strings.Contains(r.Text, "12 USD") {
		t.Fatalf("a price means selling: %v", r)
	}
	_, say = photoTalk(t, desk, nil)
	if r, _ := say(aPhoto + " à vendre"); r == nil || asked(r) || !strings.Contains(r.Text, "Comment s’appelle-t-il") {
		t.Fatalf("'à vendre' means selling: %v", r)
	}
	// Details typed instead of 1 or 2 also mean selling.
	_, say = photoTalk(t, cement, nil)
	say(aPhoto)
	if r, _ := say("Ciment blanc 8 $"); r == nil || !strings.Contains(r.Text, "8 USD") {
		t.Fatalf("details typed straight away: %v", r)
	}
}

func TestCancelForgetsThePhoto(t *testing.T) {
	cx, say := photoTalk(t, &fakePublisher{}, nil)
	say(aPhoto)
	if r, _ := say("annuler"); r == nil || cx.Publishing != nil {
		t.Fatalf("cancel: %v %+v", r, cx.Publishing)
	}
}
