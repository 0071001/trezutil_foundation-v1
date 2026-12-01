package integration

import (
	"context"
	"testing"
	"time"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/domain"
)

func TestWhatsAppInbox_OrderRetriesAndRecovery(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	inbox := postgres.NewWhatsAppInbox(db.DB)

	item := func(sender, id, text string) domain.InboundItem {
		return domain.InboundItem{AccountExternalID: "acc", Sender: sender, Message: domain.Message{
			IdempotencyKey: id, Type: domain.MessageTypeText,
			Content: &domain.MessageContent{Text: text, Data: map[string]interface{}{"answers_action_id": "a1"}}}}
	}
	add := func(want int, items ...domain.InboundItem) {
		t.Helper()
		if n, err := inbox.Enqueue(ctx, items); err != nil || n != want {
			t.Fatalf("enqueue: %d %v, want %d", n, err, want)
		}
	}
	claim := func(want string) domain.InboundItem {
		t.Helper()
		got, ok, err := inbox.Claim(ctx, time.Minute)
		if err != nil || ok != (want != "") || (ok && got.Message.IdempotencyKey != want) {
			t.Fatalf("claim: %q ok=%v err=%v, want %q", got.Message.IdempotencyKey, ok, err, want)
		}
		return got
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	add(3, item("A", "a1", "un"), item("A", "a2", "deux"), item("B", "b1", "trois"))
	add(0, item("A", "a1", "un"), item("B", "b1", "trois")) // redeliveries

	// One at a time per sender, in order; another sender is not held back.
	first := claim("a1")
	if first.Attempts != 1 || first.Message.Content.Text != "un" || first.Message.Content.Data["answers_action_id"] != "a1" {
		t.Fatalf("stored message: %+v", first)
	}
	other := claim("b1")
	claim("")
	// A failure keeps the sender's next message waiting behind it.
	must(inbox.Retry(ctx, first.ID, "database away", time.Hour))
	claim("")
	if _, err := db.DB.Exec(`UPDATE whatsapp_inbox SET available_at = NOW() WHERE provider_message_id = 'a1'`); err != nil {
		t.Fatal(err)
	}
	again := claim("a1")
	if again.Attempts != 2 {
		t.Fatalf("attempts: %d", again.Attempts)
	}
	// A process that stopped: its message is taken over once stale, not before.
	claim("")
	if _, err := db.DB.Exec(`UPDATE whatsapp_inbox SET claimed_at = NOW() - INTERVAL '5 minutes' WHERE provider_message_id = 'a1'`); err != nil {
		t.Fatal(err)
	}
	recovered := claim("a1")
	must(inbox.Bury(ctx, recovered.ID, "gave up"))
	second := claim("a2") // a set-aside message no longer blocks
	must(inbox.Complete(ctx, second.ID, domain.ReplySent, ""))
	must(inbox.Complete(ctx, other.ID, domain.ReplyNone, ""))
	if err := inbox.Complete(ctx, other.ID, domain.ReplySent, ""); err == nil {
		t.Error("a finished message cannot be finished again")
	}
	add(0, item("A", "a2", "deux")) // already handled: not taken again
	claim("")

	if _, err := db.DB.Exec(`UPDATE whatsapp_inbox SET finished_at = NOW() - INTERVAL '40 days'`); err != nil {
		t.Fatal(err)
	}
	if n, err := inbox.Cleanup(ctx, 30*24*time.Hour); err != nil || n != 2 {
		t.Errorf("cleanup removes handled messages and keeps set-aside ones: %d %v", n, err)
	}
}

func TestWhatsAppInbox_ConcurrentWorkersNeverShareASender(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	inbox := postgres.NewWhatsAppInbox(db.DB)
	var items []domain.InboundItem
	for _, sender := range []string{"A", "B", "C"} {
		for _, n := range []string{"1", "2", "3", "4"} {
			items = append(items, domain.InboundItem{AccountExternalID: "acc", Sender: sender, Message: domain.Message{IdempotencyKey: sender + n}})
		}
	}
	if _, err := inbox.Enqueue(ctx, items); err != nil {
		t.Fatal(err)
	}
	claimed := make(chan domain.InboundItem, 32)
	done := make(chan struct{})
	for w := 0; w < 6; w++ {
		go func() {
			defer func() { done <- struct{}{} }()
			for {
				item, ok, err := inbox.Claim(ctx, time.Minute)
				if err != nil {
					t.Error(err)
					return
				}
				if !ok {
					return
				}
				claimed <- item
			}
		}()
	}
	for w := 0; w < 6; w++ {
		<-done
	}
	close(claimed)
	first := map[string]string{}
	for item := range claimed {
		if earlier, twice := first[item.Sender]; twice {
			t.Errorf("sender %s handled twice at once: %s and %s", item.Sender, earlier, item.Message.IdempotencyKey)
		}
		first[item.Sender] = item.Message.IdempotencyKey
	}
	if len(first) != 3 || first["A"] != "A1" || first["B"] != "B1" || first["C"] != "C1" {
		t.Errorf("each sender's first message, once: %v", first)
	}
}

func TestPaymentNotices_KeptUntilSentAndNotForEver(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	store := postgres.NewPaymentNoticeStore(db.DB)
	notice := domain.PaymentNotice{PaymentID: "p1", UserID: "u1", OrganizationID: "o1", OrderID: "or1", Phone: "+243810000001", Language: "fr"}
	for _, n := range []domain.PaymentNotice{notice, notice, {PaymentID: "old", UserID: "u1", OrganizationID: "o1", OrderID: "or2", Phone: "+243810000001"}} {
		if err := store.Save(ctx, n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.DB.Exec(`UPDATE whatsapp_payment_watches SET created_at = NOW() - INTERVAL '2 days' WHERE payment_id = 'old'`); err != nil {
		t.Fatal(err)
	}
	pending, err := store.Pending(ctx, 24*time.Hour)
	if err != nil || len(pending) != 1 || pending[0] != notice {
		t.Fatalf("pending: %+v %v", pending, err)
	}
	if err := store.Delete(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if pending, err = store.Pending(ctx, 24*time.Hour); err != nil || len(pending) != 0 {
		t.Fatalf("after sending: %+v %v", pending, err)
	}
}

func TestNegotiationNotices_FollowedMarkedAndStopped(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	store := postgres.NewNegotiationNoticeStore(db.DB)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []domain.NegotiationNotice{{NegotiationID: "n1", UserID: "u1", Phone: "+243810000001", Language: "fr"},
		{NegotiationID: "n1", UserID: "u1", Phone: "+243810000001"}, {NegotiationID: "n2", UserID: "u1", Phone: "+243810000001"}, {NegotiationID: "n3", UserID: "u2", Phone: "+243810000002"}} {
		must(store.Save(ctx, n))
	}
	must(store.MarkSeen(ctx, "n1", []string{"offer:o1", "declined:p2"}))
	pending, err := store.Pending(ctx, time.Hour)
	must(err)
	if len(pending) != 3 || pending[0].Language != "fr" || len(pending[0].Seen) != 2 || pending[0].Seen[0] != "offer:o1" {
		t.Fatalf("pending: %+v", pending)
	}
	must(store.DeleteForUser(ctx, "u1"))
	pending, err = store.Pending(ctx, time.Hour)
	must(err)
	if len(pending) != 1 || pending[0].NegotiationID != "n3" {
		t.Fatalf("after stop: %+v", pending)
	}
	must(store.Delete(ctx, "n3"))
	if pending, err = store.Pending(ctx, time.Hour); err != nil || len(pending) != 0 {
		t.Fatalf("after delete: %+v %v", pending, err)
	}
}
