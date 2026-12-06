package integration

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/trezutil/trezutil/infrastructure/postgres"
	"github.com/trezutil/trezutil/internal/domain"
)

// Refresh sessions on real PostgreSQL (migration 000055): one winner when the same token is spent twice at once,
// theft detection revokes the family, sign-out everywhere.
func TestAuthSessions_StoreRules(t *testing.T) {
	tdb := NewTestDB(t)
	defer tdb.Close()
	ctx := context.Background()
	store := postgres.NewAuthSessionRepository(tdb.DB)
	now := int64(1_800_000_000)
	reg := func(id, family, user string) {
		t.Helper()
		if err := store.Register(ctx, domain.RefreshSession{ID: id, FamilyID: family, UserID: user, ExpiresAt: now + 3600}, now); err != nil {
			t.Fatal(err)
		}
	}
	reg("s1", "f1", "u1")
	reg("s1", "f1", "u1") // registering twice is harmless

	if r, _, _ := store.Consume(ctx, "nope", now, 10); r != domain.ConsumeUnknown {
		t.Fatalf("unknown: %v", r)
	}

	// The same token spent by 8 requests at once: exactly one wins.
	var ok, raced int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			switch r, _, err := store.Consume(ctx, "s1", now, 10); {
			case err != nil:
				t.Error(err)
			case r == domain.ConsumeOK:
				atomic.AddInt32(&ok, 1)
			case r == domain.ConsumeRaced:
				atomic.AddInt32(&raced, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 1 || raced != 7 {
		t.Fatalf("one winner expected: ok=%d raced=%d", ok, raced)
	}

	// Theft: a successor exists, the spent token comes back after the grace.
	reg("s2", "f1", "u1")
	if r, _, _ := store.Consume(ctx, "s1", now+60, 10); r != domain.ConsumeReused {
		t.Fatalf("reuse: %v", r)
	}
	if r, _, _ := store.Consume(ctx, "s2", now+61, 10); r != domain.ConsumeRevoked {
		t.Fatalf("the family must be revoked: %v", r)
	}

	// Expired and sign-out everywhere.
	if err := store.Register(ctx, domain.RefreshSession{ID: "old", FamilyID: "f2", UserID: "u2", ExpiresAt: now - 1}, now-100); err != nil {
		t.Fatal(err)
	}
	if r, _, _ := store.Consume(ctx, "old", now, 10); r != domain.ConsumeExpired {
		t.Fatalf("expired: %v", r)
	}
	reg("a", "fa", "u3")
	reg("b", "fb", "u3")
	reg("c", "fc", "u4")
	if err := store.RevokeUser(ctx, "u3", now); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if r, _, _ := store.Consume(ctx, id, now, 10); r != domain.ConsumeRevoked {
			t.Fatalf("%s: %v", id, r)
		}
	}
	if r, _, _ := store.Consume(ctx, "c", now, 10); r != domain.ConsumeOK {
		t.Fatalf("another user's session was ended: %v", r)
	}
}
