package whatsapp

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

type noticeStore struct {
	mu      sync.Mutex
	pending []domain.PaymentNotice
	deleted []string
}

func (s *noticeStore) Save(context.Context, domain.PaymentNotice) error { return nil }
func (s *noticeStore) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleted = append(s.deleted, id)
	return nil
}
func (s *noticeStore) Pending(context.Context, time.Duration) ([]domain.PaymentNotice, error) {
	return s.pending, nil
}
func (s *noticeStore) removed() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.deleted...)
}

type settledGateway struct {
	domain.ChatPaymentGateway
	status domain.PaymentStatus
}

func (g settledGateway) Status(context.Context, string, string, string) (domain.ChatPayment, error) {
	return domain.ChatPayment{Status: g.status}, nil
}

type noticeSender struct{ sent chan string }

func (s noticeSender) SendOutbound(_ context.Context, to string, messages []whatsappinfra.OutboundMessage) error {
	s.sent <- to + " " + messages[0].Text
	return nil
}

func TestAPaymentStillOwedANoticeIsReportedAfterARestart(t *testing.T) {
	store := &noticeStore{pending: []domain.PaymentNotice{{PaymentID: "p1", UserID: "u1", OrganizationID: "o1", OrderID: "order-1", Phone: "+243810000001", Language: "fr"}}}
	sender := noticeSender{sent: make(chan string, 4)}
	b := NewBridge(BridgeConfig{Payments: settledGateway{status: domain.PaymentStatusCaptured}, Sender: sender, Notices: store, WebURL: "https://example.test"})
	b.watchInterval, b.watchLength = time.Millisecond, time.Second
	if err := b.ResumePaymentWatches(context.Background()); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-sender.sent:
		if !strings.Contains(got, "+243810000001 Paiement reçu") || !strings.Contains(got, "https://example.test/purchases/order-1") {
			t.Errorf("notice: %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("nothing sent")
	}
	for deadline := time.Now().Add(2 * time.Second); len(store.removed()) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("the notice stays owed once sent")
		}
		time.Sleep(time.Millisecond)
	}
	if got := store.removed(); len(got) != 1 || got[0] != "p1" {
		t.Errorf("removed: %v", got)
	}
}

func TestASenderOverTheLimitIsWarnedOnce(t *testing.T) {
	b := NewBridge(BridgeConfig{SenderLimit: 2})
	for i := 0; i < 2; i++ {
		if limited, _ := b.tooMany("u1"); limited {
			t.Fatalf("message %d limited", i+1)
		}
	}
	if limited, notice := b.tooMany("u1"); !limited || notice == nil || !strings.Contains(notice.Text, "Rien n’a été modifié") {
		t.Errorf("third: %v %+v", limited, notice)
	}
	if limited, notice := b.tooMany("u1"); !limited || notice != nil {
		t.Errorf("fourth is dropped without another warning: %v %+v", limited, notice)
	}
	if limited, _ := b.tooMany("u2"); limited {
		t.Error("another person has their own count")
	}
	unlimited := NewBridge(BridgeConfig{})
	for i := 0; i < 500; i++ {
		if limited, _ := unlimited.tooMany("u1"); limited {
			t.Fatal("no limit configured")
		}
	}
}
