package integration

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/domain"
)

// The delivery engine on real PostgreSQL (migration 000053): zone fallback, the courier race, the limit per courier,
// the conditional step and the handover counter.
func TestDelivery_StoreRules(t *testing.T) {
	tdb := NewTestDB(t)
	defer tdb.Close()
	db := tdb.DB
	ctx := context.Background()
	store := postgres.NewDeliveryStore(db)
	now := time.Now().UTC().Truncate(time.Microsecond)

	// Zones: the platform's, replaced by the seller's own once it defines one.
	platform, _ := domain.NewDeliveryZone(nil, "Gombe", 500, "USD", 1, now)
	if err := store.CreateZone(ctx, platform); err != nil {
		t.Fatal(err)
	}
	org := "org-1"
	if zs, err := store.ZonesFor(ctx, org); err != nil || len(zs) != 1 || zs[0].ID != platform.ID {
		t.Fatalf("platform zones: %v %v", zs, err)
	}
	own, _ := domain.NewDeliveryZone(&org, "Ma zone", 900, "USD", 1, now)
	if err := store.CreateZone(ctx, own); err != nil {
		t.Fatal(err)
	}
	if zs, _ := store.ZonesFor(ctx, org); len(zs) != 1 || zs[0].ID != own.ID {
		t.Fatalf("own zones: %v", zs)
	}
	own.Active = false
	if err := store.UpdateZone(ctx, own); err != nil {
		t.Fatal(err)
	}
	if zs, _ := store.ZonesFor(ctx, org); len(zs) != 1 || zs[0].ID != platform.ID {
		t.Fatalf("an inactive own zone falls back to the platform's: %v", zs)
	}

	set, _ := store.GetSettings(ctx, org)
	if !set.Offers || !set.SelfDelivery || !set.CourierAllowed {
		t.Fatalf("defaults: %+v", set)
	}
	set.CourierAllowed = false
	if err := store.SaveSettings(ctx, set); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.GetSettings(ctx, org); got.CourierAllowed {
		t.Fatal("settings were not saved")
	}

	c1, _ := domain.NewCourier("user-1", "Joël", "+243810000001", domain.VehicleMotorbike, []string{platform.ID}, now)
	c1.Approved, c1.Online = true, true
	c2, _ := domain.NewCourier("user-2", "Awa", "+243810000002", domain.VehicleBicycle, []string{platform.ID}, now)
	for _, c := range []*domain.Courier{c1, c2} {
		if err := store.CreateCourier(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	dup, _ := domain.NewCourier("user-1", "Joël bis", "+243810000009", domain.VehicleCar, []string{platform.ID}, now)
	if err := store.CreateCourier(ctx, dup); !errors.Is(err, domain.ErrInvalidDelivery) {
		t.Fatalf("one profile per person: %v", err)
	}
	got, err := store.FindCourierByUser(ctx, "user-1")
	if err != nil || !got.Serves(platform.ID) || got.Vehicle != domain.VehicleMotorbike {
		t.Fatalf("courier: %+v %v", got, err)
	}

	newDelivery := func(order string) *domain.Delivery {
		d, err := domain.NewDelivery(domain.NewDeliveryInput{OrderID: order, OrganizationID: org, BuyerID: "buyer", Zone: platform,
			Address: "Avenue 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000003"}, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.CreateDelivery(ctx, d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := newDelivery("order-1")
	if err := store.CreateDelivery(ctx, &domain.Delivery{ID: "x", OrderID: "order-1", OrganizationID: org, BuyerID: "b", Status: domain.ParcelPlaced, ZoneID: platform.ID, ZoneName: "G", Currency: "USD", Address: "a", ReceiverName: "n", ReceiverPhone: "p", Version: 1, CreatedAt: now, UpdatedAt: now}); !errors.Is(err, domain.ErrDeliveryAlreadyExists) {
		t.Fatalf("one delivery per order: %v", err)
	}

	// A step needs the status it expects.
	if ok, err := store.Move(ctx, d.ID, domain.ParcelReady, domain.ParcelSeekingCourier, domain.DeliveryChange{}, now); err != nil || ok {
		t.Fatalf("moved from the wrong status: %v %v", ok, err)
	}
	for _, to := range []domain.DeliveryStatus{domain.ParcelPreparing, domain.ParcelReady, domain.ParcelSeekingCourier} {
		from := map[domain.DeliveryStatus]domain.DeliveryStatus{domain.ParcelPreparing: domain.ParcelPlaced, domain.ParcelReady: domain.ParcelPreparing, domain.ParcelSeekingCourier: domain.ParcelReady}[to]
		if ok, err := store.Move(ctx, d.ID, from, to, domain.DeliveryChange{}, now); err != nil || !ok {
			t.Fatalf("move to %s: %v %v", to, ok, err)
		}
	}
	if board, _ := store.Board(ctx, []string{platform.ID}, 10); len(board) != 1 {
		t.Fatalf("board: %v", board)
	}
	if board, _ := store.Board(ctx, []string{"elsewhere"}, 10); len(board) != 0 {
		t.Fatalf("board of another zone: %v", board)
	}

	// Eight couriers' worth of clicks, one winner.
	var won, taken atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		who := c1.ID
		if i%2 == 1 {
			who = c2.ID
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := store.Claim(ctx, d.ID, who, 450, domain.MaxCourierOpen, now)
			switch {
			case err != nil:
				t.Errorf("claim: %v", err)
			case ok:
				won.Add(1)
			default:
				taken.Add(1)
			}
		}()
	}
	wg.Wait()
	if won.Load() != 1 || taken.Load() != 7 {
		t.Fatalf("won %d, refused %d", won.Load(), taken.Load())
	}
	claimed, _ := store.FindDelivery(ctx, d.ID)
	if claimed.Status != domain.ParcelAssigned || claimed.CourierID == nil || claimed.CourierPayout != 450 || claimed.Carrier != domain.CarrierCourier {
		t.Fatalf("claimed: %+v", claimed)
	}

	// The limit per courier holds even when the clicks are simultaneous.
	var orders []*domain.Delivery
	for i := 0; i < 6; i++ {
		o := newDelivery("order-b" + string(rune('a'+i)))
		for _, step := range [][2]domain.DeliveryStatus{{domain.ParcelPlaced, domain.ParcelPreparing}, {domain.ParcelPreparing, domain.ParcelReady}, {domain.ParcelReady, domain.ParcelSeekingCourier}} {
			if ok, err := store.Move(ctx, o.ID, step[0], step[1], domain.DeliveryChange{}, now); err != nil || !ok {
				t.Fatal(err)
			}
		}
		orders = append(orders, o)
	}
	holder := *claimed.CourierID
	var okCount, busy atomic.Int32
	for _, o := range orders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := store.Claim(ctx, o.ID, holder, 450, domain.MaxCourierOpen, now)
			switch {
			case errors.Is(err, domain.ErrCourierBusy):
				busy.Add(1)
			case err != nil:
				t.Errorf("claim: %v", err)
			case ok:
				okCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if int(okCount.Load()) != domain.MaxCourierOpen-1 {
		t.Fatalf("a courier holding one delivery may take %d more, took %d", domain.MaxCourierOpen-1, okCount.Load())
	}
	if active, _ := store.ListForCourier(ctx, holder, true, 50); len(active) != domain.MaxCourierOpen {
		t.Fatalf("active: %d", len(active))
	}

	// Release, pick up, a wrong code counted in SQL, delivery counted for the courier.
	if ok, _ := store.Move(ctx, d.ID, domain.ParcelAssigned, domain.ParcelInTransit, domain.DeliveryChange{}, now); !ok {
		t.Fatal("pick-up")
	}
	var last int
	for i := 0; i < 3; i++ {
		last, _ = store.NoteHandoverAttempt(ctx, d.ID)
	}
	if last != 3 {
		t.Fatalf("attempts: %d", last)
	}
	if ok, err := store.Move(ctx, d.ID, domain.ParcelInTransit, domain.ParcelDelivered, domain.DeliveryChange{}, now); err != nil || !ok {
		t.Fatalf("delivered: %v %v", ok, err)
	}
	if c, _ := store.FindCourier(ctx, holder); c.DeliveriesDone != 1 {
		t.Fatalf("the courier's count: %d", c.DeliveriesDone)
	}

	// Releasing clears the courier.
	for _, o := range orders {
		cur, _ := store.FindDelivery(ctx, o.ID)
		if cur.Status == domain.ParcelAssigned {
			if ok, _ := store.Move(ctx, o.ID, domain.ParcelAssigned, domain.ParcelSeekingCourier, domain.DeliveryChange{ClearCourier: true}, now); !ok {
				t.Fatal("release")
			}
			back, _ := store.FindDelivery(ctx, o.ID)
			if back.CourierID != nil || back.CourierPayout != 0 || back.Carrier != "" {
				t.Fatalf("release left traces: %+v", back)
			}
			break
		}
	}

	// Positions: one row per side, replaced on every report, forgotten on request.
	for _, lat := range []float64{-4.30, -4.31} {
		if err := store.SavePosition(ctx, domain.DeliveryPosition{DeliveryID: d.ID, Party: domain.PartyCourier, Latitude: lat, Longitude: 15.3, AccuracyM: 10, At: now}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SavePosition(ctx, domain.DeliveryPosition{DeliveryID: d.ID, Party: domain.PartyBuyer, Latitude: -4.4, Longitude: 15.4, At: now}); err != nil {
		t.Fatal(err)
	}
	if ps, _ := store.Positions(ctx, d.ID); len(ps) != 2 {
		t.Fatalf("positions: %v", ps)
	} else {
		for _, p := range ps {
			if p.Party == domain.PartyCourier && p.Latitude != -4.31 {
				t.Fatalf("the last position must win: %v", p)
			}
		}
	}
	if err := store.ClearPositions(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if ps, _ := store.Positions(ctx, d.ID); len(ps) != 0 {
		t.Fatalf("positions kept: %v", ps)
	}

	// Timeline.
	for _, kind := range []string{"PLACED", "PREPARING"} {
		if err := store.AddEvent(ctx, &domain.DeliveryEvent{ID: domain.NewID(), DeliveryID: d.ID, Kind: kind, ActorID: "u", CreatedAt: now}); err != nil {
			t.Fatal(err)
		}
	}
	if ev, _ := store.Events(ctx, d.ID); len(ev) != 2 {
		t.Fatalf("events: %d", len(ev))
	}
	if list, _ := store.ListForOrganization(ctx, org, []domain.DeliveryStatus{domain.ParcelDelivered}, 10); len(list) != 1 {
		t.Fatalf("organization list by status: %d", len(list))
	}
	if list, _ := store.ListForBuyer(ctx, "buyer", 50); len(list) != 7 {
		t.Fatalf("buyer list: %d", len(list))
	}
}

// The WhatsApp bookkeeping: what the buyer was told, what couriers were alerted of, who is online in a zone.
func TestDelivery_NoticesBookkeeping(t *testing.T) {
	tdb := NewTestDB(t)
	defer tdb.Close()
	ctx := context.Background()
	store := postgres.NewDeliveryStore(tdb.DB)
	now := time.Now().UTC()

	zone, _ := domain.NewDeliveryZone(nil, "Gombe", 500, "USD", 1, now)
	other, _ := domain.NewDeliveryZone(nil, "Limete", 700, "USD", 2, now)
	for _, z := range []*domain.DeliveryZone{zone, other} {
		if err := store.CreateZone(ctx, z); err != nil {
			t.Fatal(err)
		}
	}
	online, _ := domain.NewCourier("u1", "Joël", "+243810000001", domain.VehicleMotorbike, []string{zone.ID}, now)
	online.Approved, online.Online = true, true
	elsewhere, _ := domain.NewCourier("u2", "Awa", "+243810000002", domain.VehicleMotorbike, []string{other.ID}, now)
	elsewhere.Approved, elsewhere.Online = true, true
	offline, _ := domain.NewCourier("u3", "Paul", "+243810000003", domain.VehicleMotorbike, []string{zone.ID}, now)
	offline.Approved = true
	unapproved, _ := domain.NewCourier("u4", "Eve", "+243810000004", domain.VehicleMotorbike, []string{zone.ID}, now)
	unapproved.Online = true
	for _, c := range []*domain.Courier{online, elsewhere, offline, unapproved} {
		if err := store.CreateCourier(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := store.OnlineCouriersFor(ctx, zone.ID, 10); len(got) != 1 || got[0].ID != online.ID {
		t.Fatalf("only an approved, online courier of the zone is alerted: %v", got)
	}

	d, _ := domain.NewDelivery(domain.NewDeliveryInput{OrderID: "o1", OrganizationID: "org", BuyerID: "buyer", Zone: zone,
		Address: "Avenue 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000009"}, now)
	if err := store.CreateDelivery(ctx, d); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.ActiveForBuyer(ctx, "buyer"); got == nil || got.ID != d.ID {
		t.Fatalf("active: %v", got)
	}
	if _, err := store.ActiveForBuyer(ctx, "nobody"); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Fatalf("nobody: %v", err)
	}
	move := func(from, to domain.DeliveryStatus) {
		if ok, err := store.Move(ctx, d.ID, from, to, domain.DeliveryChange{}, now); err != nil || !ok {
			t.Fatalf("%s -> %s: %v %v", from, to, ok, err)
		}
	}
	move(domain.ParcelPlaced, domain.ParcelPreparing)
	move(domain.ParcelPreparing, domain.ParcelReady)
	if got, _ := store.PendingBuyerNotices(ctx, 10); len(got) != 0 {
		t.Fatalf("nothing to tell before a courier: %v", got)
	}
	move(domain.ParcelReady, domain.ParcelSeekingCourier)
	if got, _ := store.PendingBoardAlerts(ctx, 10); len(got) != 1 {
		t.Fatalf("a request on the board is announced: %v", got)
	}
	if err := store.MarkBoardAlerted(ctx, d.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.PendingBoardAlerts(ctx, 10); len(got) != 0 {
		t.Fatalf("announced once: %v", got)
	}
	// Back on the board after a release: announced again.
	ok, err := store.Claim(ctx, d.ID, online.ID, 450, domain.MaxCourierOpen, now)
	if err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	if got, _ := store.PendingBuyerNotices(ctx, 10); len(got) != 1 || got[0].Status != domain.ParcelAssigned {
		t.Fatalf("the buyer is told of the courier: %v", got)
	}
	if err := store.MarkBuyerNotified(ctx, d.ID, domain.ParcelAssigned); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.PendingBuyerNotices(ctx, 10); len(got) != 0 {
		t.Fatalf("told once: %v", got)
	}
	move(domain.ParcelAssigned, domain.ParcelInTransit)
	if got, _ := store.PendingBuyerNotices(ctx, 10); len(got) != 1 || got[0].Status != domain.ParcelInTransit {
		t.Fatalf("each step is a new notice: %v", got)
	}
	if ok, _ := store.Move(ctx, d.ID, domain.ParcelInTransit, domain.ParcelFailed, domain.DeliveryChange{}, now); !ok {
		t.Fatal("failed")
	}
	if ok, _ := store.Move(ctx, d.ID, domain.ParcelFailed, domain.ParcelReady, domain.DeliveryChange{ClearCourier: true}, now); !ok {
		t.Fatal("retry")
	}
	move(domain.ParcelReady, domain.ParcelSeekingCourier)
	if got, _ := store.PendingBoardAlerts(ctx, 10); len(got) != 1 {
		t.Fatalf("back on the board: announced again: %v", got)
	}
}
