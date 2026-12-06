package delivery

import (
	"context"
	"fmt"
	"strings"

	"github.com/trezutil/trezutil/internal/domain"
)

// WithWhatsApp tells the engine how to reach people: phones looks up a user's number, portalURL is the web address
// of the app (tracking links are portalURL + "/suivi/" + token).
func (s *Service) WithWhatsApp(phones func(ctx context.Context, userID string) string, portalURL string) *Service {
	s.phones = phones
	s.portal = strings.TrimRight(portalURL, "/")
	return s
}

// TrackURL is the link that opens the live map of one side of a delivery, or "" when the engine has no web address.
func (s *Service) TrackURL(deliveryID, party string) string {
	if s.portal == "" {
		return ""
	}
	return s.portal + "/suivi/" + s.TrackToken(deliveryID, party)
}

// Notice is one WhatsApp message the engine wants sent.
type Notice struct {
	DeliveryID string
	Kind       string // "buyer" or "board"
	Status     domain.DeliveryStatus
	Phone      string
	Text       string
}

func money(minor int64, currency string) string {
	return fmt.Sprintf("%.2f %s", float64(minor)/100, currency)
}

// BuyerLines words, for the buyer, what a status means: what to expect, the code to give, the link to follow.
func (s *Service) buyerText(d *domain.Delivery, courier *domain.Courier) string {
	code, link := domain.HandoverCode(s.secret, d.ID), s.TrackURL(d.ID, domain.PartyBuyer)
	who := d.CarrierName
	phone := d.CarrierPhone
	if courier != nil {
		who, phone = courier.Name, courier.Phone
	}
	var b strings.Builder
	switch d.Status {
	case domain.ParcelAssigned:
		fmt.Fprintf(&b, "Livreur trouvé : %s (%s). Il va récupérer votre colis.", who, phone)
	case domain.ParcelInTransit:
		fmt.Fprintf(&b, "Votre colis est en route avec %s (%s).", who, phone)
	case domain.ParcelDelivered:
		return "Votre colis est livré. Merci d’avoir choisi Trezutil !"
	case domain.ParcelFailed:
		reason := d.FailureReason
		if reason == "" {
			reason = "personne n’a pu le recevoir"
		}
		return fmt.Sprintf("La livraison n’a pas pu être faite : %s. Le vendeur va vous recontacter pour une nouvelle tentative.", reason)
	case domain.ParcelCancelled:
		return "Votre livraison a été annulée."
	default:
		return ""
	}
	fmt.Fprintf(&b, "\nCode de remise : %s. Ne le donnez qu’au moment de recevoir le colis.", code)
	if link != "" {
		fmt.Fprintf(&b, "\nSuivre en direct (et partager votre position) : %s", link)
	}
	return b.String()
}

// PendingNotices lists what should be sent now: the buyers' status changes and the alerts to couriers about requests
// on the board. Call NoticeSent once a message went out.
func (s *Service) PendingNotices(ctx context.Context) ([]Notice, error) {
	if s.phones == nil {
		return nil, nil
	}
	var out []Notice
	buyers, err := s.repo.PendingBuyerNotices(ctx, 50)
	if err != nil {
		return nil, err
	}
	for _, d := range buyers {
		var courier *domain.Courier
		if d.CourierID != nil {
			courier, _ = s.repo.FindCourier(ctx, *d.CourierID)
		}
		phone := s.phones(ctx, d.BuyerID)
		text := s.buyerText(d, courier)
		if phone == "" || text == "" {
			_ = s.repo.MarkBuyerNotified(ctx, d.ID, d.Status) // nobody to tell: do not look again
			continue
		}
		out = append(out, Notice{DeliveryID: d.ID, Kind: "buyer", Status: d.Status, Phone: phone, Text: text})
	}
	board, err := s.repo.PendingBoardAlerts(ctx, 20)
	if err != nil {
		return nil, err
	}
	for _, d := range board {
		couriers, err := s.repo.OnlineCouriersFor(ctx, d.ZoneID, 20)
		if err != nil {
			return nil, err
		}
		if len(couriers) == 0 {
			_ = s.repo.MarkBoardAlerted(ctx, d.ID) // nobody online: they find it on the board when they connect
			continue
		}
		text := fmt.Sprintf("Nouvelle course à %s : gain %s. Écrivez « livraisons » pour la voir et la prendre.", d.ZoneName, money(domain.CourierPayoutFor(d.FeeMinor, s.commission), d.Currency))
		for _, c := range couriers {
			out = append(out, Notice{DeliveryID: d.ID, Kind: "board", Status: d.Status, Phone: c.Phone, Text: text})
		}
	}
	return out, nil
}

// NoticeSent records that a notice went out, so it is not sent again.
func (s *Service) NoticeSent(ctx context.Context, n Notice) error {
	if n.Kind == "board" {
		return s.repo.MarkBoardAlerted(ctx, n.DeliveryID)
	}
	return s.repo.MarkBuyerNotified(ctx, n.DeliveryID, n.Status)
}

// ActiveForBuyer returns the buyer's delivery in progress, with the code and the tracking link, for the chat.
func (s *Service) ActiveForBuyer(ctx context.Context, buyerID string) (*Detail, string, error) {
	d, err := s.repo.ActiveForBuyer(ctx, buyerID)
	if err != nil {
		return nil, "", err
	}
	det, err := s.detail(ctx, d)
	if err != nil {
		return nil, "", err
	}
	det.Code = domain.HandoverCode(s.secret, d.ID)
	return det, s.TrackURL(d.ID, domain.PartyBuyer), nil
}
