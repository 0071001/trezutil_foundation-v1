package domain

import "errors"

// ErrNegotiationNotFound is answered when the console asks for a negotiation that does not exist.
var ErrNegotiationNotFound = errors.New("negotiation not found")

/*
 * What the Trezutil team reads about negotiations. By construction it holds no buyer's target or ceiling (the
 * mandate's amounts are the buyer's own), no phone number and no message text.
 */

// AdminNegotiation is one negotiation as a line of the administration list.
type AdminNegotiation struct {
	ID, Title, Status, Currency    string
	Quantity                       int
	BuyerName                      string
	Suppliers, Answered            int
	BestUnitMinor                  int64 // lowest price a supplier has standing, or the accepted one; 0 when none
	OrderID                        string
	Deadline, CreatedAt, UpdatedAt int64
}

// AdminNegotiationDetail is a negotiation with everything the team may read about it.
type AdminNegotiationDetail struct {
	AdminNegotiation
	MaxRounds    int
	AutoCounter  bool
	Participants []AdminNegotiationParticipant
	Offers       []AdminNegotiationOffer
	Events       []AdminNegotiationEvent
	Messages     []AdminNegotiationMessage
}

// AdminNegotiationParticipant is one supplier offer asked.
type AdminNegotiationParticipant struct {
	ID, OrganizationID, SupplierName, ListingTitle, Status string
	ListUnitMinor                                          int64
	Round                                                  int
	LastActivityAt                                         int64
}

// AdminNegotiationOffer is an offer or a counter-offer.
type AdminNegotiationOffer struct {
	ParticipantID, Author, Source, Status, Note string
	Round, Quantity                             int
	UnitMinor                                   int64
	DeliveryDays                                *int
	ValidUntil, CreatedAt                       int64
}

// AdminNegotiationEvent is one line of the journal, without its data.
type AdminNegotiationEvent struct {
	ParticipantID, Actor, Kind string
	CreatedAt                  int64
}

// AdminNegotiationMessage says whether a supplier was told, never what was said or to which number.
type AdminNegotiationMessage struct {
	ParticipantID, Channel, State string
	Attempts                      int
	CreatedAt                     int64
}
