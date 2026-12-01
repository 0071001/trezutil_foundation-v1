package whatsapp

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/domain"
)

type fakeInbox struct {
	item   *domain.InboundItem
	record []string
	stored []domain.InboundItem
}

func (f *fakeInbox) Enqueue(_ context.Context, items []domain.InboundItem) (int, error) {
	f.stored = append(f.stored, items...)
	return len(items), nil
}
func (f *fakeInbox) Claim(context.Context, time.Duration) (domain.InboundItem, bool, error) {
	if f.item == nil {
		return domain.InboundItem{}, false, nil
	}
	item := *f.item
	f.item = nil
	return item, true, nil
}
func (f *fakeInbox) Complete(_ context.Context, _ int64, reply, _ string) error {
	f.record = append(f.record, "done:"+reply)
	return nil
}
func (f *fakeInbox) Retry(_ context.Context, _ int64, _ string, after time.Duration) error {
	f.record = append(f.record, "retry:"+after.String())
	return nil
}
func (f *fakeInbox) Bury(context.Context, int64, string) error {
	f.record = append(f.record, "dead")
	return nil
}
func (f *fakeInbox) Cleanup(context.Context, time.Duration) (int64, error) { return 0, nil }

type fakeDeliverer struct {
	delivery Delivery
	err      error
	panics   bool
	gaveUp   int
}

func (d *fakeDeliverer) Deliver(context.Context, domain.InboundItem) (Delivery, error) {
	if d.panics {
		panic("boom")
	}
	return d.delivery, d.err
}
func (d *fakeDeliverer) GiveUp(context.Context, domain.InboundItem) error { d.gaveUp++; return nil }

func TestWorker_Outcomes(t *testing.T) {
	cases := []struct {
		name     string
		attempts int
		deliver  fakeDeliverer
		want     string
		gaveUp   int
	}{
		{"answered", 1, fakeDeliverer{delivery: Delivery{Reply: domain.ReplySent}}, "done:sent", 0},
		{"reply refused: not run again", 1, fakeDeliverer{delivery: Delivery{Reply: domain.ReplyFailed}}, "done:failed", 0},
		{"first failure", 1, fakeDeliverer{err: errors.New("database away")}, "retry:1s", 0},
		{"second failure waits longer", 2, fakeDeliverer{err: errors.New("database away")}, "retry:2s", 0},
		{"last failure: set aside, sender told", 3, fakeDeliverer{err: errors.New("database away")}, "dead", 1},
		{"a crash in handling is a failure", 1, fakeDeliverer{panics: true}, "retry:1s", 0},
		{"stopped half way: not run again", 2, fakeDeliverer{delivery: Delivery{Reply: domain.ReplySent, Interrupted: true}}, "dead", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inbox := &fakeInbox{item: &domain.InboundItem{ID: 1, Attempts: c.attempts}}
			deliverer := c.deliver
			worker := NewWorker(WorkerConfig{Inbox: inbox, Deliverer: &deliverer, Logger: zerolog.Nop(), Delays: []time.Duration{time.Second, 2 * time.Second}})
			if !worker.Next(context.Background()) {
				t.Fatal("a message was due")
			}
			if got := strings.Join(inbox.record, ","); got != c.want || deliverer.gaveUp != c.gaveUp {
				t.Errorf("got %q (gave up %d), want %q (%d)", got, deliverer.gaveUp, c.want, c.gaveUp)
			}
			if worker.Next(context.Background()) {
				t.Error("nothing else was due")
			}
		})
	}
}

func TestWorker_AcceptRefusesAnIncompleteMessage(t *testing.T) {
	inbox := &fakeInbox{}
	worker := NewWorker(WorkerConfig{Inbox: inbox, Deliverer: &fakeDeliverer{}, Logger: zerolog.Nop()})
	good := domain.Message{IdempotencyKey: "wamid.1"}
	for _, bad := range [][3]string{{"", "243", "k"}, {"acc", "", "k"}, {"acc", "243", ""}} {
		if err := worker.Accept(context.Background(), bad[0], bad[1], "", []domain.Message{{IdempotencyKey: bad[2]}}); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
	if err := worker.Accept(context.Background(), "acc", "243", "", []domain.Message{good}); err != nil || len(inbox.stored) != 1 {
		t.Errorf("accept: %v, stored %d", err, len(inbox.stored))
	}
}
