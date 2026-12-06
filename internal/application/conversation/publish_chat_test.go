package conversation

import (
	"context"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/application/publishing"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakePublisher struct {
	err       error
	cats      []domain.Category
	published []publishing.Draft
}

func (f *fakePublisher) Target(context.Context, string) (*publishing.Target, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &publishing.Target{OrganizationID: "org-1", OrganizationName: "Gk business", SellerID: "s1", StoreID: "st1"}, nil
}
func (f *fakePublisher) GuessCategory(_ context.Context, title, _ string) (*domain.Category, error) {
	for i := range f.cats {
		if strings.Contains(strings.ToLower(title), strings.TrimSuffix(strings.ToLower(strings.Split(f.cats[i].Name, " ")[0]), "s")) {
			return &f.cats[i], nil
		}
	}
	return nil, nil
}
func (f *fakePublisher) Categories(context.Context) ([]domain.Category, error) { return f.cats, nil }
func (f *fakePublisher) Publish(_ context.Context, _ string, _ *publishing.Target, d publishing.Draft) (*domain.Listing, error) {
	f.published = append(f.published, d)
	return &domain.Listing{ID: "l1", Title: d.Title}, nil
}

func publishTalk(t *testing.T, desk *fakePublisher) (*domain.ConversationContext, func(string) *domain.ConversationResponse) {
	t.Helper()
	p := NewConversationProcessor(ProcessorConfig{}).WithPublishing(desk)
	cx := &domain.ConversationContext{Language: "fr"}
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	return cx, func(text string) *domain.ConversationResponse {
		r, handled := p.publishChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, cx,
			&ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor("seller-1", domain.ActorTypeCustomer)})
		if !handled {
			return nil
		}
		return r.Response
	}
}

func categories() []domain.Category {
	return []domain.Category{{ID: "c-bat", Name: "Matériaux de construction"}, {ID: "c-tel", Name: "Téléphones et accessoires"}, {ID: "c-ser", Name: "Services à domicile"}}
}

func TestAPhotoAndAFewLinesBecomeAnOffer(t *testing.T) {
	desk := &fakePublisher{cats: []domain.Category{{ID: "c-bat", Name: "Ciment et béton"}, {ID: "c-tel", Name: "Téléphones"}}}
	cx, say := publishTalk(t, desk)

	r := say(PhotoPrefix + "https://trezutil.test/api/v1/listing-images/i1 Ciment Lafarge 50 kg, sac neuf\n12 $ stock 40")
	for _, want := range []string{"Ciment Lafarge 50 kg", "12 USD", "Stock : 40", "Ciment et béton", "Photos : 1", "Publier cette offre dans « Gk business »"} {
		if r == nil || !strings.Contains(r.Text, want) {
			t.Fatalf("missing %q in %v", want, r)
		}
	}
	if len(desk.published) != 0 {
		t.Fatal("nothing is published before the yes")
	}
	r = say("Oui, publier")
	if r == nil || !strings.Contains(r.Text, "Publiée") || len(desk.published) != 1 {
		t.Fatalf("published: %v %v", r, desk.published)
	}
	d := desk.published[0]
	if d.Title != "Ciment Lafarge 50 kg" || d.Price != 12 || d.Currency != "USD" || d.Quantity != 40 || d.CategoryID != "c-bat" || len(d.Photos) != 1 {
		t.Errorf("draft: %+v", d)
	}
	if cx.Publishing != nil {
		t.Error("the draft is over")
	}
}

func TestMissingPiecesAreAskedOneAtATime(t *testing.T) {
	desk := &fakePublisher{cats: []domain.Category{{ID: "c-tel", Name: "Téléphones"}, {ID: "c-ser", Name: "Services"}}}
	_, say := publishTalk(t, desk)

	if r := say("publier"); r == nil || !strings.Contains(r.Text, "Envoyez-moi une photo") {
		t.Fatalf("start: %v", r)
	}
	if r := say(PhotoPrefix + "https://t/i1"); r == nil || !strings.Contains(r.Text, "Comment s’appelle-t-il") {
		t.Fatalf("a photo alone asks for the name: %v", r)
	}
	if r := say("Téléphone Samsung A15 128 Go"); r == nil || !strings.Contains(r.Text, "Quel est le prix") {
		t.Fatalf("then the price: %v", r)
	}
	if r := say("150"); r == nil || !strings.Contains(r.Text, "En dollars ou en francs") {
		t.Fatalf("a bare price asks the currency: %v", r)
	}
	r := say("dollars")
	if r == nil || !strings.Contains(r.Text, "150 USD") || !strings.Contains(r.Text, "Publier cette offre") {
		t.Fatalf("complete: %v", r)
	}
	if r := say("Modifier"); r == nil || !strings.Contains(r.Text, "Qu’est-ce qui change") {
		t.Fatalf("change: %v", r)
	}
	if r := say("prix 140 $ négociable"); r == nil || !strings.Contains(r.Text, "140 USD") || !strings.Contains(r.Text, "négociable") {
		t.Fatalf("a new price: %v", r)
	}
	if r := say("annuler"); r == nil || !strings.Contains(r.Text, "rien n’a été publié") {
		t.Fatalf("cancel: %v", r)
	}
	if len(desk.published) != 0 {
		t.Error("cancelled")
	}
}

func TestACategoryIsAskedWhenNoneFits(t *testing.T) {
	desk := &fakePublisher{cats: categories()}
	cx, say := publishTalk(t, desk)
	r := say(PhotoPrefix + "https://t/i1 Perceuse sans fil 18V, 60 $")
	if r == nil || !strings.Contains(r.Text, "Quelle catégorie") || !strings.Contains(r.Text, "1. Matériaux de construction") {
		t.Fatalf("category: %v", r)
	}
	r = say("1")
	if r == nil || !strings.Contains(r.Text, "Matériaux de construction") || !strings.Contains(r.Text, "Publier cette offre") {
		t.Fatalf("chosen: %v", r)
	}
	if cx.Publishing.CategoryID != "c-bat" {
		t.Errorf("%+v", cx.Publishing)
	}
}

func TestOnlySuppliersPublishAndOtherMessagesPass(t *testing.T) {
	desk := &fakePublisher{err: publishing.ErrNotSupplier}
	_, say := publishTalk(t, desk)
	if r := say(PhotoPrefix + "https://t/i1 Ciment 12 $"); r == nil || !strings.Contains(r.Text, "inscrivez votre entreprise") {
		t.Fatalf("a buyer sending a photo: %v", r)
	}
	desk.err = nil
	for _, text := range []string{"bonjour", "je cherche un téléphone", "où est ma livraison", "mes commandes"} {
		if say(text) != nil {
			t.Errorf("%q is not about publishing", text)
		}
	}
}
