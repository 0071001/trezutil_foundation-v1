package identity

import (
	"context"
	"errors"

	"github.com/trezutil/trezutil/internal/domain"
)

// Adding a WhatsApp number to a signed-in account (one created with Google has none): the same one-time code as the
// sign-in one, issued for this purpose and this account only. Proof of both: the session and the code received on the
// number. Two accounts are never merged, and a number is never moved from one account to another.

var (
	// ErrPhoneTaken: another account already uses the number.
	ErrPhoneTaken = errors.New("this number already belongs to another account")
	// ErrPhoneAlreadySet: the account has a number; changing it is not offered.
	ErrPhoneAlreadySet = errors.New("this account already has a phone number")
	// ErrStaffPhone: a staff account's sign-in methods are managed by the platform team.
	ErrStaffPhone = errors.New("a staff account's phone number is added by the platform team")
)

// linkable returns the account when it may receive a number.
func (s *Service) linkable(ctx context.Context, userID string) (*domain.User, error) {
	user, err := s.cfg.Users.FindByID(ctx, userID)
	if err != nil {
		return nil, domain.ErrUserNotFound
	}
	if user.IsSuspended() {
		return nil, domain.ErrUserSuspended
	}
	if user.HasAnyRole(domain.RoleAdmin, domain.RoleOperator, domain.RoleModerator) {
		return nil, ErrStaffPhone
	}
	if user.Phone != "" {
		return nil, ErrPhoneAlreadySet
	}
	return user, nil
}

// RequestPhoneLink sends a code to a number the signed-in person wants to add to their account. The answer is the same
// whether or not another account uses the number: that is only said to someone who proves they hold it.
func (s *Service) RequestPhoneLink(ctx context.Context, userID, rawPhone string) (string, int64, error) {
	phone, err := domain.ParsePhone(rawPhone)
	if err != nil {
		return "", 0, domain.ErrInvalidPhone
	}
	if _, err := s.linkable(ctx, userID); err != nil {
		return "", 0, err
	}
	return s.issueChallenge(ctx, phone, domain.OTPPurposeLink, userID)
}

// VerifyPhoneLink checks the code and adds the number to the account.
func (s *Service) VerifyPhoneLink(ctx context.Context, userID, challengeID, code string) (*domain.User, error) {
	if userID == "" || challengeID == "" || code == "" {
		return nil, domain.ErrInvalidOTP
	}
	now := s.cfg.Clock()
	challenge, err := s.cfg.Challenges.FindByID(ctx, challengeID)
	if err != nil || challenge.Purpose != domain.OTPPurposeLink || challenge.UserID != userID {
		return nil, domain.ErrInvalidOTP
	}
	if err := s.redeem(ctx, challenge, code, now); err != nil {
		return nil, err
	}
	user, err := s.linkable(ctx, userID)
	if err != nil {
		return nil, err
	}
	other, err := s.cfg.Users.FindByPhone(ctx, challenge.Phone)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return nil, err
	}
	if other != nil && other.ID != userID {
		return nil, ErrPhoneTaken
	}
	user.Phone = challenge.Phone
	if user.VerifiedAt == nil {
		user.VerifiedAt = &now
	}
	user.UpdatedAt = now
	if err := s.cfg.Users.Update(ctx, user); err != nil {
		// Lost a race for the number (unique index): it belongs to the account that took it.
		if other, ferr := s.cfg.Users.FindByPhone(ctx, challenge.Phone); ferr == nil && other != nil && other.ID != userID {
			return nil, ErrPhoneTaken
		}
		return nil, err
	}
	s.cfg.Logger.Info().Str("user_id", userID).Str("event", "phone_linked").Msg("phone number added to an account")
	if s.cfg.OnPhoneSignIn != nil {
		if err := s.cfg.OnPhoneSignIn(ctx, user.ID, user.Phone); err != nil {
			s.cfg.Logger.Error().Err(err).Str("event", "sign_in_hook_failed").Msg("team invitations could not be accepted")
		}
	}
	return user, nil
}
