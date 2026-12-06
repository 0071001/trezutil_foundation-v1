package identity

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/trezutil/trezutil/internal/domain"
)

// memSessions mirrors the rules of the PostgreSQL store (infrastructure/postgres/auth_sessions.go).
type memSessions struct {
	rows map[string]*memSession
}
type memSession struct {
	domain.RefreshSession
	used, revoked bool
	usedAt        int64
}

func newMemSessions() *memSessions { return &memSessions{rows: map[string]*memSession{}} }

func (m *memSessions) Register(_ context.Context, s domain.RefreshSession, _ int64) error {
	if _, ok := m.rows[s.ID]; !ok {
		m.rows[s.ID] = &memSession{RefreshSession: s}
	}
	return nil
}
func (m *memSessions) Consume(_ context.Context, id string, now, grace int64) (domain.ConsumeResult, *domain.RefreshSession, error) {
	r, ok := m.rows[id]
	switch {
	case !ok:
		return domain.ConsumeUnknown, nil, nil
	case r.revoked:
		return domain.ConsumeRevoked, nil, nil
	case r.used:
		if now-r.usedAt <= grace {
			return domain.ConsumeRaced, nil, nil
		}
		for _, o := range m.rows {
			if o.FamilyID == r.FamilyID {
				o.revoked = true
			}
		}
		return domain.ConsumeReused, &r.RefreshSession, nil
	case r.ExpiresAt <= now:
		return domain.ConsumeExpired, nil, nil
	}
	r.used, r.usedAt = true, now
	cp := r.RefreshSession
	return domain.ConsumeOK, &cp, nil
}
func (m *memSessions) RevokeFamily(_ context.Context, id string, _ int64) error {
	if r, ok := m.rows[id]; ok {
		for _, o := range m.rows {
			if o.FamilyID == r.FamilyID {
				o.revoked = true
			}
		}
	}
	return nil
}
func (m *memSessions) RevokeUser(_ context.Context, userID string, _ int64) error {
	for _, o := range m.rows {
		if o.UserID == userID {
			o.revoked = true
		}
	}
	return nil
}

func sessionFixture(t *testing.T, legacy bool) (*Service, *memUsers, *memSessions, *int64) {
	t.Helper()
	store := newMemUsers()
	now := int64(1_800_000_000)
	sessions := newMemSessions()
	svc, err := NewService(Config{
		Users: store, Challenges: noChallenges{}, Sender: noSender{}, Credentials: store,
		Tokens:     domain.NewJWTTokenService(domain.JWTConfig{SecretKey: strings.Repeat("s", 40), AccessTokenTTL: time.Minute, RefreshTokenTTL: 100 * 24 * time.Hour, Issuer: "t", Audience: "t"}),
		CodeSecret: strings.Repeat("c", 20), AccessTokenTTL: time.Minute, Clock: func() int64 { return now }, Logger: zerolog.Nop(),
		Sessions: sessions, AllowLegacyRefresh: legacy,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ProvisionStaff(context.Background(), store, store, StaffInput{Email: "ops@example.test", DisplayName: "Ops", Password: "a-long-test-password-1", Roles: []domain.Role{domain.RoleAdmin}}, now); err != nil {
		t.Fatal(err)
	}
	return svc, store, sessions, &now
}

func signIn(t *testing.T, svc *Service) *Session {
	t.Helper()
	s, err := svc.StaffLogin(context.Background(), "ops@example.test", "a-long-test-password-1")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRefreshRotatesAndASpentTokenIsRefused(t *testing.T) {
	svc, _, _, now := sessionFixture(t, false)
	ctx := context.Background()
	s1 := signIn(t, svc)
	s2, err := svc.Refresh(ctx, s1.RefreshToken)
	if err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	if s2.RefreshToken == s1.RefreshToken {
		t.Fatal("the refresh token must change on every use")
	}
	*now += 60
	if _, err := svc.Refresh(ctx, s1.RefreshToken); err == nil {
		t.Fatal("a spent refresh token was accepted again")
	}
	// Presenting the spent token later is theft: the descendant is revoked too.
	if _, err := svc.Refresh(ctx, s2.RefreshToken); err == nil {
		t.Fatal("the whole sign-in must be revoked after a reuse")
	}
}

func TestTwoRacingRefreshesDoNotEndTheSignIn(t *testing.T) {
	svc, _, _, now := sessionFixture(t, false)
	ctx := context.Background()
	s1 := signIn(t, svc)
	s2, err := svc.Refresh(ctx, s1.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	*now += 2 // within the race grace
	if _, err := svc.Refresh(ctx, s1.RefreshToken); err == nil {
		t.Fatal("the racing duplicate must be refused")
	}
	if _, err := svc.Refresh(ctx, s2.RefreshToken); err != nil {
		t.Fatalf("the winner's token must keep working: %v", err)
	}
}

func TestLogoutEndsTheSignInAndIsRepeatable(t *testing.T) {
	svc, _, _, _ := sessionFixture(t, false)
	ctx := context.Background()
	s1 := signIn(t, svc)
	s2, _ := svc.Refresh(ctx, s1.RefreshToken)
	if err := svc.Logout(ctx, s2.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, s2.RefreshToken); err == nil {
		t.Fatal("refresh worked after sign-out")
	}
	if err := svc.Logout(ctx, s2.RefreshToken); err != nil {
		t.Fatalf("signing out twice must not fail: %v", err)
	}
	if err := svc.Logout(ctx, "not-a-token"); err != nil {
		t.Fatalf("an unreadable token must not fail: %v", err)
	}
}

func TestLogoutAllEndsEveryDeviceButNotOtherUsers(t *testing.T) {
	svc, store, _, _ := sessionFixture(t, false)
	ctx := context.Background()
	phone := signIn(t, svc)
	laptop := signIn(t, svc)
	if err := svc.LogoutAll(ctx, phone.User.ID); err != nil {
		t.Fatal(err)
	}
	for name, tok := range map[string]string{"phone": phone.RefreshToken, "laptop": laptop.RefreshToken} {
		if _, err := svc.Refresh(ctx, tok); err == nil {
			t.Fatalf("%s kept its session after sign-out everywhere", name)
		}
	}
	// Someone else's sessions are untouched.
	if _, err := ProvisionStaff(ctx, store, store, StaffInput{Email: "two@example.test", DisplayName: "Two", Password: "another-long-password-2", Roles: []domain.Role{domain.RoleAdmin}}, 1_800_000_000); err != nil {
		t.Fatal(err)
	}
	other, err := svc.StaffLogin(ctx, "two@example.test", "another-long-password-2")
	if err != nil {
		t.Fatal(err)
	}
	_ = svc.LogoutAll(ctx, phone.User.ID)
	if _, err := svc.Refresh(ctx, other.RefreshToken); err != nil {
		t.Fatalf("another user's session was ended: %v", err)
	}
}

func TestALegacyTokenIsAdoptedOnceOrRefusedWhenTheWindowIsClosed(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		svc, _, sessions, _ := sessionFixture(t, legacy)
		ctx := context.Background()
		s := signIn(t, svc)
		sessions.rows = map[string]*memSession{} // as if issued before sessions were kept
		next, err := svc.Refresh(ctx, s.RefreshToken)
		if legacy {
			if err != nil {
				t.Fatalf("legacy window open: %v", err)
			}
			if _, err := svc.Refresh(ctx, s.RefreshToken); err == nil {
				t.Fatal("an adopted legacy token must be spendable only once")
			}
			if _, err := svc.Refresh(ctx, next.RefreshToken); err != nil && !errors.Is(err, domain.ErrInvalidOTP) {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Fatal("legacy window closed: an unknown token must be refused")
		}
	}
}

func TestASuspendedUserCannotRefresh(t *testing.T) {
	svc, store, _, _ := sessionFixture(t, false)
	s := signIn(t, svc)
	u := store.users[s.User.ID]
	u.Status = domain.UserStatusSuspended
	if _, err := svc.Refresh(context.Background(), s.RefreshToken); err == nil {
		t.Fatal("a suspended user refreshed")
	}
}
