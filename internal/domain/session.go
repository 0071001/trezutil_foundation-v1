package domain

import "context"

// RefreshClaims is what a verified refresh token says about itself.
type RefreshClaims struct {
	UserID    string
	ID        string // the token's unique id (jti)
	ExpiresAt int64
}

// RefreshInspector is implemented by token services that can verify a refresh token and expose its id.
type RefreshInspector interface {
	InspectRefreshToken(token string) (*RefreshClaims, error)
}

// RefreshSession is the server's record of one refresh token.
type RefreshSession struct {
	ID        string
	FamilyID  string // every token descended from one sign-in shares it
	UserID    string
	ExpiresAt int64
}

// ConsumeResult is what presenting a refresh token to the session store led to.
type ConsumeResult int

const (
	ConsumeOK      ConsumeResult = iota // first use: the token is spent, a successor may be issued
	ConsumeUnknown                      // no record (a token issued before sessions were kept)
	ConsumeRaced                        // spent a moment ago: two requests with the same token; refused, nothing revoked
	ConsumeReused                       // spent earlier: stolen token suspected, the whole family is now revoked
	ConsumeRevoked                      // ended by a sign-out or by a reuse
	ConsumeExpired
)

// SessionStore keeps refresh sessions.
type SessionStore interface {
	// Register records a session; registering the same id twice is not an error.
	Register(ctx context.Context, s RefreshSession, now int64) error
	// Consume spends a session. A second presentation within raceGrace seconds is ConsumeRaced; later, ConsumeReused,
	// which revokes the family. The returned session is set for ConsumeOK.
	Consume(ctx context.Context, id string, now, raceGrace int64) (ConsumeResult, *RefreshSession, error)
	// RevokeFamily ends every session descended from the sign-in that session id belongs to.
	RevokeFamily(ctx context.Context, sessionID string, now int64) error
	// RevokeUser ends every session of the user (sign out everywhere).
	RevokeUser(ctx context.Context, userID string, now int64) error
}
