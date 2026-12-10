package food

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// What people are told on WhatsApp as a food order moves: the restaurant that an order waits, the customer where it
// stands. The text is built here; sending (and the template outside WhatsApp's 24 hours) is the bridge's job.

// Notice is one message to send.
type Notice struct {
	OrderID string
	Status  domain.FoodStatus
	Kind    string // "customer" or "restaurant"
	Phone   string
	Text    string
}

// Contacts finds the numbers to write to.
type Contacts struct {
	Customer   func(ctx context.Context, userID string) string
	Restaurant func(ctx context.Context, storeID string) string
}

// WithContacts enables the notices.
func (o *Ordering) WithContacts(c Contacts) *Ordering {
	o.contacts = c
	return o
}

// Ref is the short name of an order, as shown on the kitchen board and typed back on WhatsApp.
func Ref(orderID string) string {
	r := strings.ToUpper(strings.ReplaceAll(orderID, "-", ""))
	if len(r) > 6 {
		r = r[:6]
	}
	return r
}

func money(minor int64, currency string) string {
	if minor%100 == 0 {
		return fmt.Sprintf("%d %s", minor/100, currency)
	}
	return fmt.Sprintf("%d,%02d %s", minor/100, minor%100, currency)
}

// notices builds the messages owed for an order in its present state; none for states that say nothing.
func (o *Ordering) notices(ctx context.Context, f domain.FoodOrder) []Notice {
	var out []Notice
	add := func(kind, phone, text string) {
		if phone != "" {
			out = append(out, Notice{OrderID: f.OrderID, Status: f.Status, Kind: kind, Phone: phone, Text: text})
		}
	}
	customer := func(text string) {
		if o.contacts.Customer != nil {
			add("customer", o.contacts.Customer(ctx, f.CustomerID), text)
		}
	}
	refund := ""
	if f.RefundState != domain.RefundNone {
		refund = " Vous êtes remboursé intégralement."
	}
	ref := Ref(f.OrderID)
	switch f.Status {
	case domain.FoodAwaitingAcceptance:
		if o.contacts.Restaurant != nil {
			how := "À emporter"
			if f.Mode == domain.FoodDelivery {
				how = "Livraison"
			}
			text := fmt.Sprintf("🔔 Nouvelle commande %s (%s, %s) : %s.", ref, how, money(f.TotalMinor, f.Currency), f.Summary)
			if f.Note != "" {
				text += " Message : " + f.Note + "."
			}
			minutes := int(o.acceptWindow / time.Minute)
			text += fmt.Sprintf(" Répondez « accepter %s 20 » (minutes) ou « refuser %s motif » dans les %d minutes.", ref, ref, minutes)
			add("restaurant", o.contacts.Restaurant(ctx, f.StoreID), text)
		}
		customer(fmt.Sprintf("Paiement reçu ✅ Votre commande %s est chez %s ; j’attends sa réponse.", ref, f.RestaurantName))
	case domain.FoodPreparing:
		customer(fmt.Sprintf("👨‍🍳 %s a accepté votre commande %s : prête dans environ %d minutes.", f.RestaurantName, ref, f.PrepMinutes))
	case domain.FoodReady:
		if f.Mode == domain.FoodPickup {
			customer(fmt.Sprintf("🥡 Votre commande %s est prête chez %s. Montrez le code %s pour la récupérer.", ref, f.RestaurantName, o.PickupCode(f.OrderID)))
		}
		// A delivery is announced by the delivery engine, with the courier and the handover code.
	case domain.FoodRejected:
		customer(fmt.Sprintf("%s ne peut pas prendre votre commande %s : %s.%s", f.RestaurantName, ref, strings.TrimSuffix(f.Reason, "."), refund))
	case domain.FoodExpired:
		customer(fmt.Sprintf("%s n’a pas répondu à temps pour la commande %s.%s", f.RestaurantName, ref, refund))
	}
	return out
}

// PendingNotices lists the messages not sent yet. A state with nothing to say is marked done at once.
func (o *Ordering) PendingNotices(ctx context.Context) ([]Notice, error) {
	list, err := o.food.ToNotify(ctx, 100)
	if err != nil {
		return nil, err
	}
	var out []Notice
	for _, f := range list {
		n := o.notices(ctx, f)
		if len(n) == 0 {
			if err := o.food.Notified(ctx, f.OrderID, f.Status); err != nil {
				return out, err
			}
			continue
		}
		out = append(out, n...)
	}
	return out, nil
}

// NoticeSent records that the order's present state has been announced.
func (o *Ordering) NoticeSent(ctx context.Context, n Notice) error {
	return o.food.Notified(ctx, n.OrderID, n.Status)
}

// ForRestaurant finds, among the open orders of the restaurants the actor manages, the one with this reference.
func (o *Ordering) ForRestaurant(ctx context.Context, actorID, ref string) (*domain.FoodOrder, error) {
	open, err := o.food.InStatus(ctx, []domain.FoodStatus{domain.FoodAwaitingAcceptance, domain.FoodPreparing, domain.FoodReady}, 500)
	if err != nil {
		return nil, err
	}
	ref = strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(ref), "#"))
	for i := range open {
		if Ref(open[i].OrderID) == ref && o.members.CanManage(ctx, open[i].OrganizationID, actorID) {
			return &open[i], nil
		}
	}
	return nil, domain.ErrFoodOrderNotFound
}
