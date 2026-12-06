package whatsapp

import (
	"context"
	"errors"
	"testing"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
	whatsappinfra "github.com/trezutil/trezutil/internal/infrastructure/whatsapp"
)

type fakeOutbound struct {
	err  error
	sent []string
}

func (f *fakeOutbound) SendOutbound(_ context.Context, to string, m []whatsappinfra.OutboundMessage) error {
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, to+": "+m[0].Text)
	return nil
}

type fakeTemplates struct{ sent []string }

func (f *fakeTemplates) SendTemplate(_ context.Context, to, name, lang string, params []string) (string, error) {
	f.sent = append(f.sent, to+" "+name+"/"+lang+": "+params[0])
	return "id", nil
}

type fakeNotices struct {
	pending []delivery.Notice
	done    []string
}

func (f *fakeNotices) PendingNotices(context.Context) ([]delivery.Notice, error) {
	return f.pending, nil
}
func (f *fakeNotices) NoticeSent(_ context.Context, n delivery.Notice) error {
	f.done = append(f.done, n.DeliveryID)
	return nil
}

func newNotifier(out *fakeOutbound, n *fakeNotices) *Bridge {
	b := &Bridge{sender: out, logger: zerolog.Nop()}
	return b.WithDeliveries(n)
}

func TestDeliveryNoticesGoAsATemplateWhenTheFreeMessageIsRefused(t *testing.T) {
	n := &fakeNotices{pending: []delivery.Notice{{DeliveryID: "d1", Kind: "buyer", Status: domain.ParcelInTransit, Phone: "+243810000001", Text: "Votre colis est en route"}}}
	out := &fakeOutbound{err: errors.New("outside the 24 hour window")}
	tpl := &fakeTemplates{}
	b := newNotifier(out, n).WithDeliveryTemplate(tpl, "trezutil_livraison", "fr")
	sent, err := b.NotifyDeliveries(context.Background())
	if err != nil || sent != 1 || len(tpl.sent) != 1 || tpl.sent[0] != "+243810000001 trezutil_livraison/fr: Votre colis est en route" || len(n.done) != 1 {
		t.Fatalf("sent %d %v templates %v done %v", sent, err, tpl.sent, n.done)
	}
}

func TestDeliveryNoticeIsRetriedThenGivenUpWithoutATemplate(t *testing.T) {
	n := &fakeNotices{pending: []delivery.Notice{{DeliveryID: "d1", Kind: "buyer", Status: domain.ParcelAssigned, Phone: "+243810000001", Text: "Livreur trouvé"}}}
	b := newNotifier(&fakeOutbound{err: errors.New("refused")}, n)
	for i := 0; i < noticeTries-1; i++ {
		if _, err := b.NotifyDeliveries(context.Background()); err != nil || len(n.done) != 0 {
			t.Fatalf("try %d: still pending: %v %v", i, err, n.done)
		}
	}
	if _, err := b.NotifyDeliveries(context.Background()); err != nil || len(n.done) != 1 {
		t.Fatalf("given up after %d tries: %v %v", noticeTries, err, n.done)
	}
}

func TestDeliveryNoticeGoesAsFreeTextWhenAllowed(t *testing.T) {
	n := &fakeNotices{pending: []delivery.Notice{{DeliveryID: "d1", Kind: "board", Status: domain.ParcelSeekingCourier, Phone: "+243810000002", Text: "Nouvelle course"}}}
	out := &fakeOutbound{}
	tpl := &fakeTemplates{}
	sent, _ := newNotifier(out, n).WithDeliveryTemplate(tpl, "t", "fr").NotifyDeliveries(context.Background())
	if sent != 1 || len(out.sent) != 1 || len(tpl.sent) != 0 {
		t.Fatalf("%d %v %v", sent, out.sent, tpl.sent)
	}
}
