package delivery

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
)

// ---- fakes

type fakeRepo struct {
	mu         sync.Mutex
	zones      map[string]*domain.DeliveryZone
	settings   map[string]domain.DeliverySettings
	couriers   map[string]*domain.Courier
	deliveries map[string]*domain.Delivery
	events     []*domain.DeliveryEvent
	positions  map[string]domain.DeliveryPosition
	notified   map[string]domain.DeliveryStatus
	alerted    map[string]bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{zones: map[string]*domain.DeliveryZone{}, settings: map[string]domain.DeliverySettings{}, couriers: map[string]*domain.Courier{}, deliveries: map[string]*domain.Delivery{}}
}

func (f *fakeRepo) CreateZone(_ context.Context, z *domain.DeliveryZone) error {
	f.zones[z.ID] = z
	return nil
}
func (f *fakeRepo) UpdateZone(_ context.Context, z *domain.DeliveryZone) error {
	f.zones[z.ID] = z
	return nil
}
func (f *fakeRepo) FindZone(_ context.Context, id string) (*domain.DeliveryZone, error) {
	if z, ok := f.zones[id]; ok {
		return z, nil
	}
	return nil, domain.ErrDeliveryZoneNotFound
}
func (f *fakeRepo) ZonesFor(_ context.Context, org string) ([]*domain.DeliveryZone, error) {
	var own, platform []*domain.DeliveryZone
	for _, z := range f.zones {
		if !z.Active {
			continue
		}
		if z.OrganizationID == nil {
			platform = append(platform, z)
		} else if *z.OrganizationID == org {
			own = append(own, z)
		}
	}
	if len(own) > 0 {
		return own, nil
	}
	return platform, nil
}
func (f *fakeRepo) ListZones(_ context.Context, org *string) ([]*domain.DeliveryZone, error) {
	var out []*domain.DeliveryZone
	for _, z := range f.zones {
		if (org == nil && z.OrganizationID == nil) || (org != nil && z.OrganizationID != nil && *z.OrganizationID == *org) {
			out = append(out, z)
		}
	}
	return out, nil
}
func (f *fakeRepo) GetSettings(_ context.Context, org string) (domain.DeliverySettings, error) {
	if s, ok := f.settings[org]; ok {
		return s, nil
	}
	return domain.DefaultDeliverySettings(org), nil
}
func (f *fakeRepo) SaveSettings(_ context.Context, s domain.DeliverySettings) error {
	f.settings[s.OrganizationID] = s
	return nil
}
func (f *fakeRepo) CreateCourier(_ context.Context, c *domain.Courier) error {
	f.couriers[c.ID] = c
	return nil
}
func (f *fakeRepo) FindCourier(_ context.Context, id string) (*domain.Courier, error) {
	if c, ok := f.couriers[id]; ok {
		return c, nil
	}
	return nil, domain.ErrCourierNotFound
}
func (f *fakeRepo) FindCourierByUser(_ context.Context, uid string) (*domain.Courier, error) {
	for _, c := range f.couriers {
		if c.UserID == uid {
			return c, nil
		}
	}
	return nil, domain.ErrCourierNotFound
}
func (f *fakeRepo) UpdateCourier(_ context.Context, c *domain.Courier) error {
	f.couriers[c.ID] = c
	return nil
}
func (f *fakeRepo) ListCouriersOfOrganization(_ context.Context, org string) ([]*domain.Courier, error) {
	var out []*domain.Courier
	for _, c := range f.couriers {
		if c.OrganizationID != nil && *c.OrganizationID == org {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListCouriers(context.Context, *bool) ([]*domain.Courier, error) {
	var out []*domain.Courier
	for _, c := range f.couriers {
		out = append(out, c)
	}
	return out, nil
}
func (f *fakeRepo) CreateDelivery(_ context.Context, d *domain.Delivery) error {
	for _, x := range f.deliveries {
		if x.OrderID == d.OrderID {
			return domain.ErrDeliveryAlreadyExists
		}
	}
	cp := *d
	f.deliveries[d.ID] = &cp
	return nil
}
func (f *fakeRepo) DeleteUnpaid(_ context.Context, id string) error {
	if d := f.deliveries[id]; d != nil && d.Status == domain.ParcelPlaced {
		delete(f.deliveries, id)
	}
	return nil
}
func (f *fakeRepo) FindDelivery(_ context.Context, id string) (*domain.Delivery, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if d, ok := f.deliveries[id]; ok {
		cp := *d
		return &cp, nil
	}
	return nil, domain.ErrDeliveryNotFound
}
func (f *fakeRepo) FindDeliveryByOrder(_ context.Context, order string) (*domain.Delivery, error) {
	for _, d := range f.deliveries {
		if d.OrderID == order {
			cp := *d
			return &cp, nil
		}
	}
	return nil, domain.ErrDeliveryNotFound
}
func (f *fakeRepo) ListForOrganization(_ context.Context, org string, _ []domain.DeliveryStatus, _ int) ([]*domain.Delivery, error) {
	var out []*domain.Delivery
	for _, d := range f.deliveries {
		if d.OrganizationID == org {
			cp := *d
			out = append(out, &cp)
		}
	}
	return out, nil
}
func (f *fakeRepo) ListForBuyer(_ context.Context, buyer string, _ int) ([]*domain.Delivery, error) {
	var out []*domain.Delivery
	for _, d := range f.deliveries {
		if d.BuyerID == buyer {
			cp := *d
			out = append(out, &cp)
		}
	}
	return out, nil
}
func (f *fakeRepo) Board(_ context.Context, zones []string, _ int) ([]*domain.Delivery, error) {
	var out []*domain.Delivery
	for _, d := range f.deliveries {
		for _, z := range zones {
			if d.Status == domain.ParcelSeekingCourier && d.ZoneID == z {
				cp := *d
				out = append(out, &cp)
			}
		}
	}
	return out, nil
}
func (f *fakeRepo) ListForCourier(_ context.Context, courier string, active bool, _ int) ([]*domain.Delivery, error) {
	var out []*domain.Delivery
	for _, d := range f.deliveries {
		if d.CourierID != nil && *d.CourierID == courier && (!active || d.Status == domain.ParcelAssigned || d.Status == domain.ParcelInTransit) {
			cp := *d
			out = append(out, &cp)
		}
	}
	return out, nil
}
func (f *fakeRepo) Move(_ context.Context, id string, from, to domain.DeliveryStatus, set domain.DeliveryChange, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d := f.deliveries[id]
	if d == nil || d.Status != from {
		return false, nil
	}
	d.Status = to
	if set.Carrier != "" {
		d.Carrier = set.Carrier
	}
	if set.CarrierName != nil {
		d.CarrierName = *set.CarrierName
	}
	if set.CarrierPhone != nil {
		d.CarrierPhone = *set.CarrierPhone
	}
	if set.FailureReason != nil {
		d.FailureReason = *set.FailureReason
	}
	if set.ClearCourier {
		d.CourierID, d.CourierPayout, d.Carrier = nil, 0, ""
	}
	d.UpdatedAt = now
	return true, nil
}
func (f *fakeRepo) Claim(_ context.Context, id, courier string, payout int64, maxOpen int, now time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	open := 0
	for _, d := range f.deliveries {
		if d.CourierID != nil && *d.CourierID == courier && (d.Status == domain.ParcelAssigned || d.Status == domain.ParcelInTransit) {
			open++
		}
	}
	if open >= maxOpen {
		return false, domain.ErrCourierBusy
	}
	d := f.deliveries[id]
	if d == nil || d.Status != domain.ParcelSeekingCourier || d.CourierID != nil {
		return false, nil
	}
	d.Status, d.Carrier, d.CourierID, d.CourierPayout, d.UpdatedAt = domain.ParcelAssigned, domain.CarrierCourier, &courier, payout, now
	return true, nil
}
func (f *fakeRepo) NoteHandoverAttempt(_ context.Context, id string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deliveries[id].HandoverAttempts++
	return f.deliveries[id].HandoverAttempts, nil
}
func (f *fakeRepo) PendingBuyerNotices(context.Context, int) ([]*domain.Delivery, error) {
	var out []*domain.Delivery
	for _, d := range f.deliveries {
		switch d.Status {
		case domain.ParcelAssigned, domain.ParcelInTransit, domain.ParcelDelivered, domain.ParcelFailed, domain.ParcelCancelled:
			if f.notified[d.ID] != d.Status {
				cp := *d
				out = append(out, &cp)
			}
		}
	}
	return out, nil
}
func (f *fakeRepo) MarkBuyerNotified(_ context.Context, id string, s domain.DeliveryStatus) error {
	if f.notified == nil {
		f.notified = map[string]domain.DeliveryStatus{}
	}
	f.notified[id] = s
	return nil
}
func (f *fakeRepo) PendingBoardAlerts(context.Context, int) ([]*domain.Delivery, error) {
	var out []*domain.Delivery
	for _, d := range f.deliveries {
		if d.Status == domain.ParcelSeekingCourier && !f.alerted[d.ID] {
			cp := *d
			out = append(out, &cp)
		}
	}
	return out, nil
}
func (f *fakeRepo) MarkBoardAlerted(_ context.Context, id string) error {
	if f.alerted == nil {
		f.alerted = map[string]bool{}
	}
	f.alerted[id] = true
	return nil
}
func (f *fakeRepo) OnlineCouriersFor(_ context.Context, zone string, _ int) ([]*domain.Courier, error) {
	var out []*domain.Courier
	for _, c := range f.couriers {
		if c.Online && c.Approved && c.Serves(zone) {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeRepo) ActiveForBuyer(_ context.Context, buyer string) (*domain.Delivery, error) {
	for _, d := range f.deliveries {
		if d.BuyerID == buyer && d.Status != domain.ParcelDelivered && d.Status != domain.ParcelCancelled {
			cp := *d
			return &cp, nil
		}
	}
	return nil, domain.ErrDeliveryNotFound
}
func (f *fakeRepo) SavePosition(_ context.Context, p domain.DeliveryPosition) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.positions == nil {
		f.positions = map[string]domain.DeliveryPosition{}
	}
	f.positions[p.DeliveryID+"/"+p.Party] = p
	return nil
}
func (f *fakeRepo) Positions(_ context.Context, id string) ([]domain.DeliveryPosition, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []domain.DeliveryPosition
	for k, p := range f.positions {
		if p.DeliveryID == id {
			_ = k
			out = append(out, p)
		}
	}
	return out, nil
}
func (f *fakeRepo) ClearPositions(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, p := range f.positions {
		if p.DeliveryID == id {
			delete(f.positions, k)
		}
	}
	return nil
}
func (f *fakeRepo) AddEvent(_ context.Context, e *domain.DeliveryEvent) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, e)
	return nil
}
func (f *fakeRepo) Events(_ context.Context, id string) ([]*domain.DeliveryEvent, error) {
	var out []*domain.DeliveryEvent
	for _, e := range f.events {
		if e.DeliveryID == id {
			out = append(out, e)
		}
	}
	return out, nil
}

type fakeFlow struct {
	order     *domain.Order
	prepared  int
	ready     int
	delivered int
	failDeliv error
}

func (f *fakeFlow) Order(context.Context, string) (*domain.Order, error) { return f.order, nil }
func (f *fakeFlow) Prepare(context.Context, string, string) error {
	f.prepared++
	f.order.Status = domain.OrderStatusProcessing
	return nil
}
func (f *fakeFlow) MarkReady(context.Context, string, string) error {
	f.ready++
	f.order.Status = domain.OrderStatusReadyForFulfillment
	return nil
}
func (f *fakeFlow) AddLines(_ context.Context, _, _ string, items []*domain.OrderItem) (*domain.Order, error) {
	if f.order.Status != domain.OrderStatusPendingPayment {
		return nil, errors.New("order not open")
	}
	f.order.Items = append(f.order.Items, items...)
	for _, it := range items {
		f.order.TotalAmount.AmountMinor += it.TotalPrice.AmountMinor
	}
	return f.order, nil
}
func (f *fakeFlow) Delivered(context.Context, string) error {
	f.delivered++
	return f.failDeliv
}

type fakeMembers struct{ managers map[string]bool }

func (m fakeMembers) CanManage(_ context.Context, org, user string) bool {
	return m.managers[org+"/"+user]
}
func (m fakeMembers) IsStaff(_ context.Context, user string) bool { return user == "staff" }

// ---- helpers

var secret = []byte("0123456789abcdef-secret")

type rig struct {
	t     *testing.T
	repo  *fakeRepo
	flow  *fakeFlow
	svc   *Service
	zone  *domain.DeliveryZone
	order *domain.Order
}

func newRig(t *testing.T) *rig {
	t.Helper()
	repo := newFakeRepo()
	order := &domain.Order{ID: "order-1", OrganizationID: "org-1", CustomerID: "buyer", Status: domain.OrderStatusPaid}
	flow := &fakeFlow{order: order}
	svc, err := New(repo, flow, fakeMembers{managers: map[string]bool{"org-1/seller": true}}, secret, -1)
	if err != nil {
		t.Fatal(err)
	}
	zone, _ := domain.NewDeliveryZone(nil, "Gombe", 500, "USD", 1, time.Now())
	repo.zones[zone.ID] = zone
	return &rig{t: t, repo: repo, flow: flow, svc: svc, zone: zone, order: order}
}

func (r *rig) place() *domain.Delivery {
	r.t.Helper()
	d, err := r.svc.Place(context.Background(), "buyer", r.order, PlaceInput{ZoneID: r.zone.ID, Address: "Avenue du Commerce 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000001"})
	if err != nil {
		r.t.Fatal(err)
	}
	return d
}

func (r *rig) readyToShip(d *domain.Delivery) {
	r.t.Helper()
	ctx := context.Background()
	if _, err := r.svc.StartPreparing(ctx, "seller", d.ID); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.svc.MarkReady(ctx, "seller", d.ID); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) approvedCourier(user string) *domain.Courier {
	r.t.Helper()
	ctx := context.Background()
	c, err := r.svc.RegisterCourier(ctx, user, "Joël", "+243810000002", domain.VehicleMotorbike, []string{r.zone.ID}, nil)
	if err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.svc.ApproveCourier(ctx, "staff", c.ID, true); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.svc.SetOnline(ctx, user, true); err != nil {
		r.t.Fatal(err)
	}
	return c
}

func is(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("error = %v, want %v", got, want)
	}
}

// ---- tests

func TestFeeLineMakesTheDeliveryPartOfTheOrder(t *testing.T) {
	r := newRig(t)
	items, err := r.svc.FeeLine(r.zone.ID)(context.Background(), "org-1", "USD")
	if err != nil || len(items) != 1 {
		t.Fatalf("%v %v", items, err)
	}
	if !domain.IsDeliveryLine(items[0].ListingID) || items[0].TotalPrice.AmountMinor != 500 {
		t.Errorf("fee line: %+v", items[0])
	}
	_, err = r.svc.FeeLine(r.zone.ID)(context.Background(), "org-1", "CDF")
	is(t, err, domain.ErrInvalidDelivery)
	_, err = r.svc.FeeLine("nowhere")(context.Background(), "org-1", "USD")
	is(t, err, domain.ErrDeliveryNotOffered)

	// A seller that turned delivery off offers nothing, whatever the platform zones are.
	r.repo.settings["org-1"] = domain.DeliverySettings{OrganizationID: "org-1"}
	_, err = r.svc.FeeLine(r.zone.ID)(context.Background(), "org-1", "USD")
	is(t, err, domain.ErrDeliveryNotOffered)
}

func TestASellersOwnZonesReplaceThePlatformOnes(t *testing.T) {
	r := newRig(t)
	org := "org-1"
	own, _ := domain.NewDeliveryZone(&org, "Ma zone", 900, "USD", 1, time.Now())
	r.repo.zones[own.ID] = own
	opts, _ := r.svc.Options(context.Background(), "org-1")
	if len(opts.Zones) != 1 || opts.Zones[0].ID != own.ID {
		t.Errorf("zones: %+v", opts.Zones)
	}
	other, _ := r.svc.Options(context.Background(), "org-2")
	if len(other.Zones) != 1 || other.Zones[0].ID != r.zone.ID {
		t.Errorf("another seller keeps the platform zones: %+v", other.Zones)
	}
}

func TestPlaceIsIdempotentAndOnlyForTheBuyer(t *testing.T) {
	r := newRig(t)
	a := r.place()
	b := r.place()
	if a.ID != b.ID {
		t.Error("placing twice made two deliveries")
	}
	_, err := r.svc.Place(context.Background(), "someone-else", r.order, PlaceInput{ZoneID: r.zone.ID})
	is(t, err, domain.ErrDeliveryNotYours)
	_, err = r.svc.Place(context.Background(), "buyer", &domain.Order{ID: "o2", OrganizationID: "org-1", CustomerID: "buyer"}, PlaceInput{ZoneID: r.zone.ID, Address: "x"})
	if err == nil {
		t.Error("a bad address was accepted")
	}
}

func TestSellerDeliversItselfWithTheBuyersCode(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	d := r.place()
	if r.order.Status = domain.OrderStatusPendingPayment; true {
		list, _ := r.svc.ListForSeller(ctx, "seller", "org-1", nil, 10)
		if len(list) != 0 {
			t.Error("a delivery of an unpaid order must stay out of the seller's list")
		}
		_, err := r.svc.StartPreparing(ctx, "seller", d.ID)
		is(t, err, domain.ErrDeliveryOrderNotPayable)
		r.order.Status = domain.OrderStatusPaid
	}
	_, err := r.svc.StartPreparing(ctx, "stranger", d.ID)
	is(t, err, domain.ErrDeliveryNotFound)
	r.readyToShip(d)
	if r.flow.prepared != 1 || r.flow.ready != 1 {
		t.Errorf("the order was not driven: %+v", r.flow)
	}
	_, err = r.svc.DeliverMyself(ctx, "seller", d.ID, "", "")
	is(t, err, domain.ErrInvalidDelivery)
	if _, err = r.svc.DeliverMyself(ctx, "seller", d.ID, "Marc", "+243810000003"); err != nil {
		t.Fatal(err)
	}

	det, err := r.svc.ForBuyer(ctx, "buyer", r.order.ID)
	if err != nil || det.Code == "" {
		t.Fatalf("the buyer must hold the code: %+v %v", det, err)
	}
	if _, err := r.svc.ForBuyer(ctx, "intruder", r.order.ID); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("another person must not see the delivery: %v", err)
	}
	sellerView, _ := r.svc.ForSeller(ctx, "seller", d.ID)
	if sellerView.Code != "" {
		t.Error("the seller must not read the buyer's code")
	}
	_, err = r.svc.MarkDelivered(ctx, "seller", d.ID, "0000x")
	is(t, err, domain.ErrHandoverCodeWrong)
	done, err := r.svc.MarkDelivered(ctx, "seller", d.ID, det.Code)
	if err != nil || done.Status != domain.ParcelDelivered {
		t.Fatalf("%v %v", done, err)
	}
	if r.flow.delivered != 1 {
		t.Error("the order was not closed")
	}
	if again, _ := r.svc.ForBuyer(ctx, "buyer", r.order.ID); again.Code != "" {
		t.Error("a delivered parcel has no code to give")
	}
}

func TestFiveWrongCodesLockTheHandover(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	d := r.place()
	r.readyToShip(d)
	if _, err := r.svc.DeliverMyself(ctx, "seller", d.ID, "Marc", "+243810000003"); err != nil {
		t.Fatal(err)
	}
	right := domain.HandoverCode(secret, d.ID)
	wrong := "0000"
	if right == wrong {
		wrong = "0001"
	}
	var last error
	for i := 0; i < domain.MaxHandoverAttempts; i++ {
		_, last = r.svc.MarkDelivered(ctx, "seller", d.ID, wrong)
	}
	is(t, last, domain.ErrHandoverLocked)
	_, err := r.svc.MarkDelivered(ctx, "seller", d.ID, right)
	is(t, err, domain.ErrHandoverLocked)
}

func TestCourierFlowAndFirstToClaimWins(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	d := r.place()
	r.readyToShip(d)
	c1 := r.approvedCourier("courier-1")
	r.approvedCourier("courier-2")

	if b, _ := r.svc.Board(ctx, "courier-1"); len(b) != 0 {
		t.Error("nothing is asked yet")
	}
	if _, err := r.svc.AskCourier(ctx, "seller", d.ID); err != nil {
		t.Fatal(err)
	}
	board, _ := r.svc.Board(ctx, "courier-1")
	if len(board) != 1 || board[0].PayoutMinor != 450 {
		t.Fatalf("board: %+v", board)
	}

	var wg sync.WaitGroup
	results := make([]error, 2)
	for i, u := range []string{"courier-1", "courier-2"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i] = r.svc.Claim(ctx, u, d.ID)
		}()
	}
	wg.Wait()
	won := 0
	for _, e := range results {
		if e == nil {
			won++
		} else {
			is(t, e, domain.ErrDeliveryTaken)
		}
	}
	if won != 1 {
		t.Fatalf("%d couriers took the same delivery", won)
	}

	holder := "courier-1"
	if cur, _ := r.repo.FindDelivery(ctx, d.ID); cur.CourierID != nil && *cur.CourierID != c1.ID {
		holder = "courier-2"
	}
	// release puts it back on the board for the other one
	if _, err := r.svc.Release(ctx, holder, d.ID); err != nil {
		t.Fatal(err)
	}
	if b, _ := r.svc.Board(ctx, "courier-1"); len(b) != 1 {
		t.Error("a released delivery returns to the board")
	}
	if _, err := r.svc.Claim(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.PickUp(ctx, "courier-2", d.ID); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("only the holder moves it: %v", err)
	}
	if _, err := r.svc.PickUp(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	det, _ := r.svc.ForBuyer(ctx, "buyer", r.order.ID)
	done, err := r.svc.Confirm(ctx, "courier-1", d.ID, det.Code)
	if err != nil || done.Status != domain.ParcelDelivered || done.CourierPayout != 450 {
		t.Fatalf("%+v %v", done, err)
	}
	if r.flow.delivered != 1 {
		t.Error("the order was not closed")
	}
}

func TestCouriersNeedApprovalAndHaveALimit(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	c, err := r.svc.RegisterCourier(ctx, "newbie", "Nina", "+243810000009", domain.VehicleBicycle, []string{r.zone.ID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.SetOnline(ctx, "newbie", true)
	is(t, err, domain.ErrCourierNotApproved)
	_, err = r.svc.ApproveCourier(ctx, "seller", c.ID, true)
	is(t, err, domain.ErrInsufficientPermissions)
	_, err = r.svc.RegisterCourier(ctx, "x", "X", "+243810000010", domain.VehicleCar, []string{"unknown-zone"}, nil)
	is(t, err, domain.ErrInvalidDelivery)

	r.approvedCourier("busy")
	for i := 0; i < domain.MaxCourierOpen+1; i++ {
		order := &domain.Order{ID: "o" + string(rune('a'+i)), OrganizationID: "org-1", CustomerID: "buyer", Status: domain.OrderStatusPaid}
		r.flow.order = order
		r.order = order
		d := r.place()
		r.readyToShip(d)
		if _, err := r.svc.AskCourier(ctx, "seller", d.ID); err != nil {
			t.Fatal(err)
		}
		_, err := r.svc.Claim(ctx, "busy", d.ID)
		if i < domain.MaxCourierOpen && err != nil {
			t.Fatalf("claim %d: %v", i, err)
		}
		if i == domain.MaxCourierOpen {
			is(t, err, domain.ErrCourierBusy)
		}
	}
}

func TestMissedDeliveryCanBeSentAgain(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	d := r.place()
	r.readyToShip(d)
	r.approvedCourier("courier-1")
	if _, err := r.svc.AskCourier(ctx, "seller", d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Claim(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.PickUp(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	_, err := r.svc.Missed(ctx, "courier-1", d.ID, "  ")
	is(t, err, domain.ErrInvalidDelivery)
	if _, err = r.svc.Missed(ctx, "courier-1", d.ID, "Personne à l’adresse"); err != nil {
		t.Fatal(err)
	}
	back, err := r.svc.Retry(ctx, "seller", d.ID)
	if err != nil || back.Status != domain.ParcelReady || back.CourierID != nil {
		t.Fatalf("%+v %v", back, err)
	}
	if _, err := r.svc.Cancel(ctx, "seller", d.ID, "Acheteur injoignable"); err != nil {
		t.Fatal(err)
	}
	_, err = r.svc.Retry(ctx, "seller", d.ID)
	is(t, err, domain.ErrInvalidDeliveryStep)
}

func TestHandoverCodeIsStableAndPerDelivery(t *testing.T) {
	a, b := domain.HandoverCode(secret, "d1"), domain.HandoverCode(secret, "d2")
	if len(a) != 4 || a != domain.HandoverCode(secret, "d1") {
		t.Errorf("code: %q", a)
	}
	if a == b && domain.HandoverCode(secret, "d3") == a {
		t.Error("codes should differ between deliveries")
	}
	if domain.HandoverCode([]byte("another-secret-value"), "d1") == a && domain.HandoverCode([]byte("another-secret-value"), "d9") == domain.HandoverCode(secret, "d9") {
		t.Error("the secret must matter")
	}
	if p := domain.CourierPayoutFor(1000, 1000); p != 900 {
		t.Errorf("payout %d", p)
	}
}

func TestADeliveryCompanyRegistersItsCouriers(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	org := "org-1"
	// Only someone who acts for the company can attach a courier to it.
	_, err := r.svc.RegisterCourier(ctx, "outsider", "Eve", "+243810000020", domain.VehicleCar, []string{r.zone.ID}, &org)
	is(t, err, domain.ErrInsufficientPermissions)
	c, err := r.svc.RegisterCourier(ctx, "seller", "Paul", "+243810000021", domain.VehicleMotorbike, []string{r.zone.ID}, &org)
	if err != nil || c.OrganizationID == nil || *c.OrganizationID != org {
		t.Fatalf("%+v %v", c, err)
	}
	if list, err := r.svc.ProviderCouriers(ctx, "seller", org); err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	_, err = r.svc.ProviderCouriers(ctx, "outsider", org)
	is(t, err, domain.ErrInsufficientPermissions)
}

func TestBuyerAndCourierSeeEachOtherOnlyWhileItIsOnItsWay(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	d := r.place()
	r.readyToShip(d)
	r.approvedCourier("courier-1")
	r.approvedCourier("courier-2")
	if _, err := r.svc.AskCourier(ctx, "seller", d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Claim(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}

	// Assigned: both may share and see.
	if err := r.svc.ReportPosition(ctx, "courier-1", d.ID, -4.3276, 15.3136, 12); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.ReportPosition(ctx, "buyer", d.ID, -4.3300, 15.3200, 30); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.ReportPosition(ctx, "courier-2", d.ID, -4.3, 15.3, 5); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("a courier who does not hold it must not report: %v", err)
	}
	if err := r.svc.ReportPosition(ctx, "seller", d.ID, -4.3, 15.3, 5); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("the seller is not the carrier of a courier delivery: %v", err)
	}
	if err := r.svc.ReportPosition(ctx, "buyer", d.ID, 123, 15.3, 5); !errors.Is(err, domain.ErrInvalidDelivery) {
		t.Errorf("an impossible position: %v", err)
	}

	forBuyer, err := r.svc.LiveFor(ctx, "buyer", d.ID)
	if err != nil || forBuyer.Other == nil || forBuyer.Other.Latitude != -4.3276 || forBuyer.Mine == nil || forBuyer.You != domain.PartyBuyer {
		t.Fatalf("buyer's map: %+v %v", forBuyer, err)
	}
	if forBuyer.Address != "" {
		t.Error("the buyer does not need the courier-side address")
	}
	forCourier, _ := r.svc.LiveFor(ctx, "courier-1", d.ID)
	if forCourier.Other == nil || forCourier.Other.Latitude != -4.3300 || forCourier.Address == "" {
		t.Fatalf("courier's map: %+v", forCourier)
	}
	if _, err := r.svc.LiveFor(ctx, "courier-2", d.ID); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("a stranger sees nothing: %v", err)
	}

	// A position that stops coming turns stale.
	r.svc.now = func() time.Time { return time.Now().Add(5 * time.Minute) }
	if stale, _ := r.svc.LiveFor(ctx, "buyer", d.ID); !stale.Stale {
		t.Error("an old position must be flagged")
	}
	r.svc.now = time.Now

	// Delivered: the positions are forgotten and nobody can share or read any more.
	if _, err := r.svc.PickUp(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	det, _ := r.svc.ForBuyer(ctx, "buyer", r.order.ID)
	if _, err := r.svc.Confirm(ctx, "courier-1", d.ID, det.Code); err != nil {
		t.Fatal(err)
	}
	if left, _ := r.repo.Positions(ctx, d.ID); len(left) != 0 {
		t.Errorf("positions kept after delivery: %v", left)
	}
	if err := r.svc.ReportPosition(ctx, "buyer", d.ID, -4.3, 15.3, 5); !errors.Is(err, domain.ErrInvalidDeliveryStep) {
		t.Errorf("sharing after delivery: %v", err)
	}
	if after, _ := r.svc.LiveFor(ctx, "buyer", d.ID); after.Other != nil {
		t.Error("nothing to show after delivery")
	}
}

func TestTrackingLinksNeedNoSignInAndDieWithTheDelivery(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	d := r.place()
	r.readyToShip(d)
	r.approvedCourier("courier-1")
	if _, err := r.svc.AskCourier(ctx, "seller", d.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Claim(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	buyerLink, courierLink := r.svc.TrackToken(d.ID, domain.PartyBuyer), r.svc.TrackToken(d.ID, domain.PartyCourier)
	if buyerLink == courierLink {
		t.Fatal("each side has its own link")
	}
	if err := r.svc.ReportByToken(ctx, courierLink, -4.32, 15.31, 8); err != nil {
		t.Fatal(err)
	}
	live, err := r.svc.LiveByToken(ctx, buyerLink)
	if err != nil || live.Other == nil || live.OtherName != "Joël" || live.OtherPhone == "" {
		t.Fatalf("buyer's page: %+v %v", live, err)
	}
	seen, _ := r.svc.LiveByToken(ctx, courierLink)
	if seen.OtherName != "Awa" || seen.Address == "" {
		t.Fatalf("courier's page shows the receiver: %+v", seen)
	}
	for _, bad := range []string{"", "x", d.ID + ".b.AAAA", d.ID + ".c." + buyerLink[len(buyerLink)-16:], "other." + buyerLink[len(d.ID)+1:]} {
		if _, err := r.svc.LiveByToken(ctx, bad); !errors.Is(err, domain.ErrDeliveryNotFound) {
			t.Errorf("token %q accepted: %v", bad, err)
		}
	}
	if _, err := r.svc.PickUp(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	det, _ := r.svc.ForBuyer(ctx, "buyer", r.order.ID)
	if _, err := r.svc.Confirm(ctx, "courier-1", d.ID, det.Code); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.LiveByToken(ctx, buyerLink); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("a link must die with the delivery: %v", err)
	}
}

func TestWhatsAppNoticesTellBuyersAndAlertCouriersOnce(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	r.svc.WithWhatsApp(func(_ context.Context, user string) string { return "+243800000" + user }, "https://trezutil.test")
	d := r.place()
	r.readyToShip(d)
	r.approvedCourier("courier-1")
	if _, err := r.svc.AskCourier(ctx, "seller", d.ID); err != nil {
		t.Fatal(err)
	}

	pending, err := r.svc.PendingNotices(ctx)
	if err != nil || len(pending) != 1 || pending[0].Kind != "board" || pending[0].Phone != "+243810000002" {
		t.Fatalf("the online courier of the zone is alerted: %+v %v", pending, err)
	}
	if !strings.Contains(pending[0].Text, "Gombe") || !strings.Contains(pending[0].Text, "4.50 USD") {
		t.Errorf("alert: %q", pending[0].Text)
	}
	if err := r.svc.NoticeSent(ctx, pending[0]); err != nil {
		t.Fatal(err)
	}
	if again, _ := r.svc.PendingNotices(ctx); len(again) != 0 {
		t.Errorf("an alert is sent once: %+v", again)
	}

	if _, err := r.svc.Claim(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	pending, _ = r.svc.PendingNotices(ctx)
	if len(pending) != 1 || pending[0].Kind != "buyer" || pending[0].Phone != "+243800000buyer" {
		t.Fatalf("the buyer is told: %+v", pending)
	}
	code := domain.HandoverCode(secret, d.ID)
	for _, want := range []string{"Joël", "Code de remise : " + code, "https://trezutil.test/suivi/" + d.ID + ".b."} {
		if !strings.Contains(pending[0].Text, want) {
			t.Errorf("notice lacks %q: %q", want, pending[0].Text)
		}
	}
	_ = r.svc.NoticeSent(ctx, pending[0])
	if _, err := r.svc.PickUp(ctx, "courier-1", d.ID); err != nil {
		t.Fatal(err)
	}
	if next, _ := r.svc.PendingNotices(ctx); len(next) != 1 || !strings.Contains(next[0].Text, "en route") {
		t.Fatalf("each step is announced once: %+v", next)
	}
}

func TestAttachAddsTheFeeToAnUnpaidOrderOnce(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	r.order.Status = domain.OrderStatusPendingPayment
	r.order.Currency = "USD"
	in := PlaceInput{ZoneID: r.zone.ID, Address: "Avenue du Commerce 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000001"}
	order, d, err := r.svc.Attach(ctx, "buyer", r.order.ID, in)
	if err != nil || d == nil || order.TotalAmount.AmountMinor != 500 || len(order.Items) != 1 || !domain.IsDeliveryLine(order.Items[0].ListingID) {
		t.Fatalf("%+v %+v %v", order, d, err)
	}
	// Asking again changes nothing.
	again, d2, err := r.svc.Attach(ctx, "buyer", r.order.ID, in)
	if err != nil || d2.ID != d.ID || again.TotalAmount.AmountMinor != 500 {
		t.Fatalf("the fee must not be added twice: %+v %v", again, err)
	}
	if _, _, err := r.svc.Attach(ctx, "stranger", r.order.ID, in); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("someone else's order: %v", err)
	}
}

func TestAttachWithdrawsTheDeliveryWhenTheOrderRefusesTheFee(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	r.order.Status = domain.OrderStatusPaid // too late: the total is fixed
	in := PlaceInput{ZoneID: r.zone.ID, Address: "Avenue du Commerce 12, près de la pharmacie", ReceiverName: "Awa", ReceiverPhone: "+243810000001"}
	if _, _, err := r.svc.Attach(ctx, "buyer", r.order.ID, in); err == nil {
		t.Fatal("a paid order took a fee")
	}
	if _, err := r.repo.FindDeliveryByOrder(ctx, r.order.ID); !errors.Is(err, domain.ErrDeliveryNotFound) {
		t.Errorf("a delivery was left without its fee: %v", err)
	}
}
