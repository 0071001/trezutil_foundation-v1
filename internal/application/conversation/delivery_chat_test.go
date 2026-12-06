package conversation

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeParcels struct {
	courier   *domain.Courier
	board     []delivery.BoardItem
	mine      []*domain.Delivery
	buyerOf   *delivery.Detail
	did       []string
	reported  [][2]float64
	rightCode string
	zones     []*domain.DeliveryZone
	attached  []delivery.PlaceInput
	refuse    bool
}

func (f *fakeParcels) ActiveForBuyer(context.Context, string) (*delivery.Detail, string, error) {
	if f.buyerOf == nil {
		return nil, "", domain.ErrDeliveryNotFound
	}
	return f.buyerOf, "https://trezutil.test/suivi/abc", nil
}
func (f *fakeParcels) Options(context.Context, string) (*delivery.Options, error) {
	return &delivery.Options{Offers: len(f.zones) > 0, Zones: f.zones}, nil
}
func (f *fakeParcels) Attach(_ context.Context, _, orderID string, in delivery.PlaceInput) (*domain.Order, *domain.Delivery, error) {
	if f.refuse {
		return nil, nil, domain.ErrInvalidDelivery
	}
	f.attached = append(f.attached, in)
	return &domain.Order{ID: orderID, TotalAmount: domain.NewMoney(4000+500, "USD")}, &domain.Delivery{ID: "d1"}, nil
}
func (f *fakeParcels) MyCourier(context.Context, string) (*domain.Courier, error) {
	if f.courier == nil {
		return nil, domain.ErrCourierNotFound
	}
	return f.courier, nil
}
func (f *fakeParcels) SetOnline(_ context.Context, _ string, on bool) (*domain.Courier, error) {
	f.courier.Online = on
	f.did = append(f.did, map[bool]string{true: "online", false: "offline"}[on])
	return f.courier, nil
}
func (f *fakeParcels) Board(context.Context, string) ([]delivery.BoardItem, error) {
	return f.board, nil
}
func (f *fakeParcels) Claim(_ context.Context, _, id string) (*domain.Delivery, error) {
	f.did = append(f.did, "claim "+id)
	d := &domain.Delivery{ID: id, Status: domain.ParcelAssigned, Address: "Av. 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000001", UpdatedAt: time.Now()}
	f.mine = []*domain.Delivery{d}
	return d, nil
}
func (f *fakeParcels) PickUp(_ context.Context, _, id string) (*domain.Delivery, error) {
	f.did = append(f.did, "pickup "+id)
	f.mine[0].Status = domain.ParcelInTransit
	return f.mine[0], nil
}
func (f *fakeParcels) Confirm(_ context.Context, _, id, code string) (*domain.Delivery, error) {
	if code != f.rightCode {
		return nil, domain.ErrHandoverCodeWrong
	}
	f.did = append(f.did, "confirm "+id)
	f.mine = nil
	return &domain.Delivery{ID: id, Status: domain.ParcelDelivered}, nil
}
func (f *fakeParcels) Missed(_ context.Context, _, id, reason string) (*domain.Delivery, error) {
	f.did = append(f.did, "missed "+id+" "+reason)
	return &domain.Delivery{ID: id, Status: domain.ParcelFailed}, nil
}
func (f *fakeParcels) MyDeliveries(context.Context, string, bool) ([]*domain.Delivery, error) {
	return f.mine, nil
}
func (f *fakeParcels) ReportPosition(_ context.Context, _, _ string, lat, lng float64, _ int) error {
	f.reported = append(f.reported, [2]float64{lat, lng})
	return nil
}
func (f *fakeParcels) TrackURL(id, party string) string {
	return "https://trezutil.test/suivi/" + id + "." + party[:1]
}

func parcelTalk(t *testing.T, desk *fakeParcels) func(string) *domain.ConversationResponse {
	t.Helper()
	p := NewConversationProcessor(ProcessorConfig{}).WithDeliveries(desk)
	cx := &domain.ConversationContext{Language: "fr"}
	return func(text string) *domain.ConversationResponse {
		ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
		result, handled := p.deliveryChat(ctx, &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}, cx,
			&ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor("user-1", domain.ActorTypeCustomer)})
		if !handled {
			return nil
		}
		return result.Response
	}
}

func TestBuyerAsksWhereTheParcelIs(t *testing.T) {
	desk := &fakeParcels{}
	say := parcelTalk(t, desk)
	if r := say("Où est ma livraison ?"); r == nil || !strings.Contains(r.Text, "aucune livraison") {
		t.Fatalf("nothing on its way: %v", r)
	}
	courier := &domain.Courier{Name: "Joël", Phone: "+243810000002"}
	desk.buyerOf = &delivery.Detail{Delivery: &domain.Delivery{ID: "d1", Status: domain.ParcelInTransit}, Courier: courier, Code: "4821"}
	r := say("où est mon colis")
	for _, want := range []string{"En route", "Joël", "4821", "https://trezutil.test/suivi/abc", "position"} {
		if r == nil || !strings.Contains(r.Text, want) {
			t.Fatalf("missing %q in %v", want, r)
		}
	}
	if r := say(LocationPrefix + "-4.327600 15.313600"); r == nil || len(desk.reported) != 1 || desk.reported[0][0] != -4.3276 {
		t.Fatalf("the buyer's location goes to the courier: %v %v", r, desk.reported)
	}
	if say("je cherche un téléphone") != nil || say("bonjour") != nil {
		t.Error("other messages are not about a parcel")
	}
}

func TestCourierTakesCarriesAndDeliversFromWhatsApp(t *testing.T) {
	desk := &fakeParcels{rightCode: "4821", courier: &domain.Courier{ID: "c1", Name: "Joël", Online: false},
		board: []delivery.BoardItem{{ID: "aaaa-1111-3f9a", ZoneName: "Gombe", PayoutMinor: 450, Currency: "USD"}}}
	say := parcelTalk(t, desk)

	if r := say("livraisons"); r == nil || !strings.Contains(r.Text, "Courses disponibles") || !strings.Contains(r.Text, "prendre 3f9a") || !strings.Contains(r.Text, "4.50 USD") {
		t.Fatalf("board: %v", r)
	} else if got, _ := r.Metadata["suggestions"].([]string); len(got) != 1 || got[0] != "Prendre 3f9a" {
		t.Errorf("buttons: %v", got)
	}
	if r := say("en ligne"); r == nil || !strings.Contains(r.Text, "en ligne") {
		t.Fatalf("online: %v", r)
	}
	if r := say("prendre 3f9a"); r == nil || !strings.Contains(r.Text, "C’est à vous") || !strings.Contains(r.Text, "Av. 12") || !strings.Contains(r.Text, "+243810000001") {
		t.Fatalf("take: %v", r)
	}
	if r := say("prendre 0000"); r == nil || !strings.Contains(r.Text, "n’est plus disponible") {
		t.Fatalf("a gone delivery: %v", r)
	}
	if r := say("Je suis en route"); r == nil || !strings.Contains(r.Text, "l’acheteur est prévenu") {
		t.Fatalf("on my way: %v", r)
	}
	if r := say("1111"); r == nil || !strings.Contains(r.Text, "code est faux") {
		t.Fatalf("a wrong bare code: %v", r)
	}
	if r := say("livré 4821"); r == nil || !strings.Contains(r.Text, "Livré, merci") {
		t.Fatalf("delivered: %v", r)
	}
	if got := strings.Join(desk.did, "; "); got != "online; claim aaaa-1111-3f9a; pickup aaaa-1111-3f9a; confirm aaaa-1111-3f9a" {
		t.Errorf("done: %s", got)
	}
	if r := say("4821"); r != nil {
		t.Error("a bare number is not a code when nothing is in transit")
	}
}

func TestOnlyCouriersHaveCourierCommandsAndMissedNeedsAReason(t *testing.T) {
	desk := &fakeParcels{}
	say := parcelTalk(t, desk)
	for _, text := range []string{"livraisons", "en route", "prendre 3f9a", "livré 4821", "en ligne", "4821"} {
		if say(text) != nil {
			t.Errorf("%q is not for someone without a courier profile", text)
		}
	}
	desk.courier = &domain.Courier{ID: "c1", Name: "Joël", Online: true}
	desk.mine = []*domain.Delivery{{ID: "d9", Status: domain.ParcelInTransit}}
	if r := say("manqué"); r == nil || !strings.Contains(r.Text, "Dites pourquoi") || len(desk.did) != 0 {
		t.Fatalf("a missed parcel needs a reason: %v", r)
	}
	if r := say("manqué personne à l’adresse"); r == nil || !strings.Contains(r.Text, "C’est noté") || len(desk.did) != 1 {
		t.Fatalf("missed: %v", r)
	}
	if r := say(LocationPrefix + "-4.3 15.3"); r == nil || len(desk.reported) != 1 {
		t.Fatalf("a courier's location: %v %v", r, desk.reported)
	}
}

func newShippingTalk(t *testing.T, desk *fakeParcels) (*ConversationProcessor, *domain.ConversationContext, func(string) *domain.ConversationResponse) {
	t.Helper()
	p := NewConversationProcessor(ProcessorConfig{}).WithDeliveries(desk)
	cx := &domain.ConversationContext{Language: "fr"}
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	conv := &domain.Conversation{ID: "c1", Channel: domain.ChannelWhatsApp}
	return p, cx, func(text string) *domain.ConversationResponse {
		result, handled := p.deliveryChat(ctx, conv, cx, &ProcessRequest{MessageText: text, Channel: domain.ChannelWhatsApp, Actor: domain.NewCommerceActor("user-1", domain.ActorTypeCustomer)})
		if !handled {
			return nil
		}
		return result.Response
	}
}

func TestShippingIsChosenBeforeThePayment(t *testing.T) {
	gombe, _ := domain.NewDeliveryZone(nil, "Gombe", 500, "USD", 1, time.Now())
	limete, _ := domain.NewDeliveryZone(nil, "Limete", 700, "USD", 2, time.Now())
	desk := &fakeParcels{zones: []*domain.DeliveryZone{gombe, limete}}
	p, cx, say := newShippingTalk(t, desk)
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)

	resp := domain.NewConversationResponse("Commande créée.", "fr")
	if !p.startShipping(ctx, cx, resp, "order-1", "org-1", domain.NewMoney(4000, "USD")) || cx.Shipping == nil {
		t.Fatal("the seller delivers: the way of receiving is asked first")
	}
	if !strings.Contains(resp.Text, "Comment voulez-vous le recevoir") {
		t.Errorf("question: %q", resp.Text)
	}

	r := say("Livraison")
	if r == nil || !strings.Contains(r.Text, "1. Gombe — 5 USD") || !strings.Contains(r.Text, "2. Limete") {
		t.Fatalf("zones: %v", r)
	}
	if r := say("2"); r == nil || !strings.Contains(r.Text, "Limete : livraison 7 USD") || !strings.Contains(r.Text, "repère") {
		t.Fatalf("a zone by number: %v", r)
	}
	if r := say("rue 1"); r == nil || !strings.Contains(r.Text, "adresse complète") {
		t.Fatalf("a too short address: %v", r)
	}
	r = say("Avenue du Commerce 12, près de la pharmacie")
	if r == nil || !strings.Contains(r.Text, "Total avec la livraison : 47 USD") || len(desk.attached) != 0 {
		t.Fatalf("nothing is added before the yes: %v %v", r, desk.attached)
	}
	if r := say("Changer l’adresse"); r == nil || !strings.Contains(r.Text, "nouvelle adresse") {
		t.Fatalf("change: %v", r)
	}
	say("Avenue de la Paix 3, face à l’école")
	r = say("Oui")
	if r == nil || !strings.Contains(r.Text, "Livraison ajoutée") || len(desk.attached) != 1 || desk.attached[0].ZoneID != limete.ID || !strings.Contains(desk.attached[0].Address, "Paix") {
		t.Fatalf("confirmed: %v %v", r, desk.attached)
	}
	if cx.Shipping != nil {
		t.Error("the question is over")
	}
}

func TestPickupAndAbandonKeepTheOrder(t *testing.T) {
	gombe, _ := domain.NewDeliveryZone(nil, "Gombe", 500, "USD", 1, time.Now())
	desk := &fakeParcels{zones: []*domain.DeliveryZone{gombe}}
	p, cx, say := newShippingTalk(t, desk)
	ctx := context.WithValue(context.Background(), channelKey{}, domain.ChannelWhatsApp)
	start := func() {
		p.startShipping(ctx, cx, domain.NewConversationResponse("ok", "fr"), "order-1", "org-1", domain.NewMoney(4000, "USD"))
	}
	start()
	if r := say("Retrait chez le vendeur"); r == nil || !strings.Contains(r.Text, "sans frais de livraison") || cx.Shipping != nil || len(desk.attached) != 0 {
		t.Fatalf("pick-up: %v", r)
	}
	start()
	if r := say("plus tard"); r == nil || !strings.Contains(r.Text, "commande est gardée") || cx.Shipping != nil {
		t.Fatalf("later: %v", r)
	}
	// A seller that does not deliver is not asked.
	desk.zones = nil
	if p.startShipping(ctx, cx, domain.NewConversationResponse("ok", "fr"), "order-2", "org-1", domain.NewMoney(4000, "USD")) {
		t.Error("no delivery offered: no question")
	}
	// An order the engine refuses is not lost: the buyer may retry or pick up.
	desk.zones, desk.refuse = []*domain.DeliveryZone{gombe}, true
	start()
	say("livraison")
	say("Gombe")
	say("Avenue du Commerce 12, près de la pharmacie")
	if r := say("oui"); r == nil || !strings.Contains(r.Text, "pas pu ajouter la livraison") || cx.Shipping == nil {
		t.Fatalf("a refused delivery: %v", r)
	}
}
