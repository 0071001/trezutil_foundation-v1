package integration

import (
	"context"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/domain"
)

func TestWebhookEvents_ARedeliveryIsNotClaimedAgain(t *testing.T) {
	db := NewTestDB(t)
	defer db.Close()
	ctx := context.Background()
	store := postgres.NewWebhookEventStore(db.DB)

	claim := func(want bool, why string) {
		t.Helper()
		got, err := store.TryClaim(ctx, domain.ChannelWhatsApp, "wamid.1")
		if err != nil || got != want {
			t.Fatalf("%s: claimed %v %v, want %v", why, got, err, want)
		}
	}
	claim(true, "first delivery")
	claim(false, "redelivered while processing")
	if err := store.MarkProcessed(ctx, domain.ChannelWhatsApp, "wamid.1"); err != nil {
		t.Fatal(err)
	}
	claim(false, "redelivered once processed")
}
