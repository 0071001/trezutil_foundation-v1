package conversation

import (
	"context"
	"strings"
	"testing"

	"github.com/trezutil/trezutil/internal/application/food"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeKitchen struct {
	placed   []food.Checkout
	accepted int
	rejected string
	ready    bool
}

func (k *fakeKitchen) menu() *food.Menu {
	return &food.Menu{
		Card:     food.Card{Restaurant: domain.Restaurant{StoreID: "s1", Name: "Chez Mama", Currency: "USD", PickupAllowed: true}},
		Sections: []domain.MenuSection{{ID: "p", Name: "Plats"}, {ID: "b", Name: "Boissons"}},
		Dishes: []domain.Dish{
			{ListingID: "poulet", SectionID: "p", Title: "Poulet braisé", PriceMinor: 800, Currency: "USD", Published: true, Available: true, ImageURL: "https://trezutil.test/api/v1/listing-images/1",
				Groups: []domain.OptionGroup{{ID: "side", Name: "Accompagnement", Min: 1, Max: 1, Options: []domain.Option{{ID: "fr", Name: "Frites", Available: true}, {ID: "pl", Name: "Plantain", PriceDeltaMinor: 100, Available: true}}}}},
			{ListingID: "jus", SectionID: "b", Title: "Jus de gingembre", PriceMinor: 200, Currency: "USD", Published: true, Available: true},
			{ListingID: "off", SectionID: "p", Title: "Poisson", PriceMinor: 900, Currency: "USD", Published: true, Available: false},
		},
	}
}

func (k *fakeKitchen) Nearby(context.Context, domain.NearbyQuery) ([]food.Card, error) {
	return []food.Card{{Restaurant: domain.Restaurant{StoreID: "s1", Name: "Chez Mama"}, Km: 0.6}, {Restaurant: domain.Restaurant{StoreID: "s2", Name: "Grill Lemba"}, Km: 4.2, State: domain.ClosedNow}}, nil
}
func (k *fakeKitchen) Menu(context.Context, string) (*food.Menu, error) { return k.menu(), nil }

// Quote prices like the server: from the menu, with the options.
func (k *fakeKitchen) Quote(_ context.Context, c food.Cart) (*food.Quote, error) {
	m := k.menu()
	q := &food.Quote{Restaurant: m.Card.Restaurant, Mode: c.Mode, Currency: "USD", PrepMinutes: 20, Zones: []*domain.DeliveryZone{{ID: "z1", Name: "Gombe", FeeMinor: 300, Currency: "USD"}}}
	for _, line := range c.Lines {
		for _, d := range m.Dishes {
			if d.ListingID == line.ListingID {
				unit, chosen, err := domain.PriceDish(d.PriceMinor, d.Groups, line.Choices)
				if err != nil {
					return nil, err
				}
				q.Lines = append(q.Lines, food.QuoteLine{ListingID: d.ListingID, Title: d.Title, Quantity: line.Quantity, UnitMinor: unit, LineMinor: unit * int64(line.Quantity), Options: chosen})
				q.SubtotalMinor += unit * int64(line.Quantity)
			}
		}
	}
	if c.ZoneID == "z1" {
		q.FeeMinor = 300
	}
	q.TotalMinor = q.SubtotalMinor + q.FeeMinor
	return q, nil
}
func (k *fakeKitchen) Place(ctx context.Context, _ string, in food.Checkout) (*domain.FoodOrder, error) {
	k.placed = append(k.placed, in)
	q, _ := k.Quote(ctx, in.Cart)
	return &domain.FoodOrder{OrderID: "abc123-order", TotalMinor: q.TotalMinor, Currency: "USD"}, nil
}
func (k *fakeKitchen) ForRestaurant(_ context.Context, actor, ref string) (*domain.FoodOrder, error) {
	if actor != "chef" || !strings.EqualFold(ref, "abc123") {
		return nil, domain.ErrFoodOrderNotFound
	}
	return &domain.FoodOrder{OrderID: "abc123-order", Mode: domain.FoodDelivery}, nil
}
func (k *fakeKitchen) Accept(_ context.Context, _, _ string, minutes int) (*domain.FoodOrder, error) {
	k.accepted = minutes
	return &domain.FoodOrder{}, nil
}
func (k *fakeKitchen) Reject(_ context.Context, _, _, reason string) (*domain.FoodOrder, error) {
	k.rejected = reason
	return &domain.FoodOrder{}, nil
}
func (k *fakeKitchen) Ready(context.Context, string, string) (*domain.FoodOrder, error) {
	k.ready = true
	return &domain.FoodOrder{Mode: domain.FoodDelivery}, nil
}

func foodTalk(t *testing.T, kitchen *fakeKitchen, actor string) (*domain.ConversationContext, func(string) *domain.ConversationResponse) {
	t.Helper()
	p := NewConversationProcessor(ProcessorConfig{}).WithFood(kitchen, func(context.Context, string) string { return "+243810000001" })
	p.webURL = "https://trezutil.test"
	cx := &domain.ConversationContext{Language: "fr"}
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	return cx, func(text string) *domain.ConversationResponse {
		r, handled := p.foodChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, cx,
			&ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor(actor, domain.ActorTypeCustomer)})
		if !handled {
			return nil
		}
		return r.Response
	}
}

func must(t *testing.T, r *domain.ConversationResponse, wants ...string) {
	t.Helper()
	if r == nil {
		t.Fatalf("no answer, expected %q", wants)
	}
	for _, w := range wants {
		if !strings.Contains(r.Text, w) {
			t.Fatalf("missing %q in:\n%s", w, r.Text)
		}
	}
}

func TestOrderingAMealOnWhatsApp(t *testing.T) {
	kitchen := &fakeKitchen{}
	cx, say := foodTalk(t, kitchen, "buyer")

	must(t, say("j'ai faim"), "votre position")
	must(t, say("@@location -4.31 15.30"), "1. Chez Mama — 0.6 km — ouvert", "2. Grill Lemba — 4.2 km — fermé")
	menu := say("1")
	must(t, menu, "*Plats*", "1. Poulet braisé — 8 USD", "*Boissons*", "2. Jus de gingembre — 2 USD")
	if strings.Contains(menu.Text, "Poisson") {
		t.Fatal("a sold-out dish is offered")
	}
	photos, _ := menu.Metadata["photos"].([]map[string]string)
	if len(photos) != 1 || !strings.Contains(photos[0]["caption"], "Poulet braisé") || !strings.HasPrefix(photos[0]["url"], "https://") {
		t.Fatalf("photos: %v", menu.Metadata["photos"])
	}

	must(t, say("1x2"), "Accompagnement", "1. Frites", "2. Plantain (+1 USD)")
	must(t, say("3"), "Envoyez un des numéros")
	must(t, say("2"), "Ajouté : 2 × Poulet braisé", "2 × Poulet braisé (Plantain) — 18 USD", "commander")
	must(t, say("2"), "Ajouté : 1 × Jus de gingembre", "Plats : 20 USD")
	// A question in the middle passes through and the cart is kept.
	if r := say("où est ma livraison ?"); r != nil {
		t.Fatalf("an unrelated question was captured: %s", r.Text)
	}
	must(t, say("commander"), "1. Livraison", "2. Je viens la chercher")
	must(t, say("1"), "1. Gombe — 3 USD")
	must(t, say("1"), "Votre adresse")
	must(t, say("avenue du Commerce 12, à côté de la pharmacie"), "*Total : 23 USD*", "Répondez « oui »")
	if len(kitchen.placed) != 0 {
		t.Fatal("nothing is ordered before the yes")
	}
	must(t, say("oui"), "Commande ABC123", "23 USD", "https://trezutil.test/purchases/abc123-order")
	if len(kitchen.placed) != 1 {
		t.Fatalf("placed %d times", len(kitchen.placed))
	}
	in := kitchen.placed[0]
	if in.Mode != domain.FoodDelivery || in.ZoneID != "z1" || in.ReceiverPhone != "+243810000001" || in.IdempotencyKey == "" || len(in.Lines) != 2 ||
		in.Lines[0].Quantity != 2 || in.Lines[0].Choices[0].OptionIDs[0] != "pl" {
		t.Fatalf("checkout: %+v", in)
	}
	if cx.Food != nil {
		t.Fatal("the order is over")
	}
}

func TestPickupAndCancelOnWhatsApp(t *testing.T) {
	kitchen := &fakeKitchen{}
	cx, say := foodTalk(t, kitchen, "buyer")
	must(t, say("restaurants près de moi"), "position")
	say("@@location -4.31 15.30")
	say("1")
	say("2")
	say("commander")
	must(t, say("2"), "À récupérer au restaurant", "*Total : 2 USD*")
	must(t, say("annuler"), "rien n’a été commandé")
	if cx.Food != nil || len(kitchen.placed) != 0 {
		t.Fatal("cancel must forget the cart")
	}
}

func TestOtherPositionsAreNotTakenForMeals(t *testing.T) {
	_, say := foodTalk(t, &fakeKitchen{}, "buyer")
	if r := say("@@location -4.31 15.30"); r != nil {
		t.Fatalf("a position shared outside an order belongs to the delivery chat: %s", r.Text)
	}
	if r := say("bonjour"); r != nil {
		t.Fatalf("captured: %s", r.Text)
	}
}

func TestTheRestaurantAnswersFromWhatsApp(t *testing.T) {
	kitchen := &fakeKitchen{}
	_, say := foodTalk(t, kitchen, "chef")
	must(t, say("accepter ABC123"), "Dans combien de minutes")
	must(t, say("accepter abc123 25"), "Acceptée", "prête ABC123")
	must(t, say("refuser #abc123 plus de poulet"), "Refusée", "remboursé")
	must(t, say("prête abc123"), "Marquée prête", "livreur")
	if kitchen.accepted != 25 || kitchen.rejected != "plus de poulet" || !kitchen.ready {
		t.Fatalf("%+v", kitchen)
	}
	// Someone else cannot answer for the restaurant.
	_, other := foodTalk(t, kitchen, "someone")
	must(t, other("accepter abc123 10"), "Aucune commande ABC123")
}
