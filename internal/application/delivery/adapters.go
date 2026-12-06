package delivery

import (
	"context"
	"errors"

	"github.com/trezutil/trezutil/internal/application"
	"github.com/trezutil/trezutil/internal/domain"
)

// orderFlow drives the order lifecycle for the delivery engine: the seller's delivery steps carry the order
// along, so nobody has to do the same thing twice.
type orderFlow struct {
	uc     *application.OrderUseCases
	orders domain.OrderRepository
}

func (f orderFlow) Order(ctx context.Context, id string) (*domain.Order, error) {
	return f.orders.FindByID(ctx, id)
}

// Prepare takes a paid order to PROCESSING, confirming it first (which consumes the stock).
func (f orderFlow) Prepare(ctx context.Context, actorID, orderID string) error {
	o, err := f.orders.FindByID(ctx, orderID)
	if err != nil {
		return err
	}
	if o.Status == domain.OrderStatusPaid {
		if _, err := f.uc.ConfirmOrder(ctx, actorID, orderID); err != nil {
			return err
		}
		o.Status = domain.OrderStatusConfirmed
	}
	if o.Status == domain.OrderStatusConfirmed {
		_, err := f.uc.StartProcessing(ctx, actorID, orderID)
		return err
	}
	if o.Status == domain.OrderStatusProcessing {
		return nil // already there: the step is repeated, not refused
	}
	return errors.New("the order is not in a state that can be prepared")
}

func (f orderFlow) MarkReady(ctx context.Context, actorID, orderID string) error {
	o, err := f.orders.FindByID(ctx, orderID)
	if err != nil {
		return err
	}
	if o.Status == domain.OrderStatusReadyForFulfillment {
		return nil
	}
	_, err = f.uc.ReadyForFulfillment(ctx, actorID, orderID)
	return err
}

func (f orderFlow) AddLines(ctx context.Context, buyerID, orderID string, items []*domain.OrderItem) (*domain.Order, error) {
	return f.uc.AddExtraLines(ctx, buyerID, orderID, items)
}

func (f orderFlow) Delivered(ctx context.Context, orderID string) error {
	_, err := f.uc.FulfilDelivered(ctx, orderID)
	return err
}

// members says who acts for a seller organization.
type members struct {
	orgs  domain.OrganizationRepository
	users domain.UserRepository
}

func (m members) IsStaff(ctx context.Context, userID string) bool {
	u, err := m.users.FindByID(ctx, userID)
	return err == nil && !u.IsSuspended() && (u.HasRole(domain.RoleAdmin) || u.HasRole(domain.RoleOperator))
}

func (m members) CanManage(ctx context.Context, organizationID, userID string) bool {
	if organizationID == "" || userID == "" {
		return false
	}
	if m.IsStaff(ctx, userID) {
		return true
	}
	role, err := m.orgs.GetMemberRole(ctx, organizationID, userID)
	if err != nil {
		return false
	}
	switch role {
	case domain.OrganizationRoleOwner, domain.OrganizationRoleAdmin, domain.OrganizationRoleManager,
		domain.OrganizationRoleSales, domain.OrganizationRoleOperations:
		return true
	}
	return false
}

// NewOrderFlow connects the engine to the order lifecycle.
func NewOrderFlow(uc *application.OrderUseCases, orders domain.OrderRepository) OrderFlow {
	return orderFlow{uc: uc, orders: orders}
}

// NewMembers connects the engine to organization memberships and platform roles.
func NewMembers(orgs domain.OrganizationRepository, users domain.UserRepository) Members {
	return members{orgs: orgs, users: users}
}
