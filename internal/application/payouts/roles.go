package payouts

import (
	"context"

	"github.com/trezutil/trezutil/internal/application/delivery"
	"github.com/trezutil/trezutil/internal/domain"
)

type roles struct {
	users domain.UserRepository
	team  delivery.Members
}

// NewRoles: only the administrator role (not operators) handles money; a business's managers read their statement.
func NewRoles(orgs domain.OrganizationRepository, users domain.UserRepository) Roles {
	return roles{users: users, team: delivery.NewMembers(orgs, users)}
}

func (r roles) IsAdmin(ctx context.Context, userID string) bool {
	u, err := r.users.FindByID(ctx, userID)
	return err == nil && u != nil && !u.IsSuspended() && u.HasRole(domain.RoleAdmin)
}

func (r roles) CanManage(ctx context.Context, organizationID, userID string) bool {
	return r.team.CanManage(ctx, organizationID, userID)
}
