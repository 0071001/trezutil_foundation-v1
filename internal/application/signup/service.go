// Package signup is registering from a chat, for a person whose number the channel has already proven: give a name to
// buy, or register a business and open its shop to sell. The rules are those of the website's registration
// (supplieronboarding): registering never makes a supplier verified.
package signup

import (
	"context"
	"errors"
	"strings"

	"github.com/trezutil/trezutil/internal/application/supplieronboarding"
	"github.com/trezutil/trezutil/internal/domain"
)

// Users is the account store.
type Users interface {
	FindByID(ctx context.Context, id string) (*domain.User, error)
	Update(ctx context.Context, user *domain.User) error
}

// Memberships lists the businesses a person belongs to.
type Memberships interface {
	FindMembershipsByUserID(ctx context.Context, userID string) ([]domain.OrganizationMember, error)
}

// Organizations reads a business.
type Organizations interface {
	FindByID(ctx context.Context, id string) (*domain.Organization, error)
}

// Stores lists the shops of a business.
type Stores interface {
	FindByOrganizationID(ctx context.Context, organizationID string) ([]domain.Store, error)
}

// ShopCreator opens a shop, checking that the actor may.
type ShopCreator interface {
	CreateStore(ctx context.Context, actorID string, store *domain.Store) error
}

// Registrar is the supplier registration of the website.
type Registrar interface {
	Start(ctx context.Context, userID string, d supplieronboarding.Details) (*domain.SupplierApplication, error)
}

// Account is where a person stands.
type Account struct {
	Name           string // empty while the account only has its default name
	Phone          string
	OrganizationID string // a business they may manage, "" without one
	Business       string
	HasShop        bool
}

// Service registers people from a conversation.
type Service struct {
	users   Users
	members Memberships
	orgs    Organizations
	stores  Stores
	shops   ShopCreator
	reg     Registrar
}

// New builds the service.
func New(users Users, members Memberships, orgs Organizations, stores Stores, shops ShopCreator, reg Registrar) *Service {
	return &Service{users: users, members: members, orgs: orgs, stores: stores, shops: shops, reg: reg}
}

var (
	ErrSuspended = errors.New("this account is suspended")
	ErrName      = errors.New("not a usable name")
)

// defaultName is the name accounts are created with when none is known.
const defaultName = "Trezutil user"

func (s *Service) user(ctx context.Context, userID string) (*domain.User, error) {
	u, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u.IsSuspended() {
		return nil, ErrSuspended
	}
	return u, nil
}

// Account says what the person already has. Among several businesses, one with a shop comes first.
func (s *Service) Account(ctx context.Context, userID string) (*Account, error) {
	u, err := s.user(ctx, userID)
	if err != nil {
		return nil, err
	}
	a := &Account{Phone: u.Phone}
	if n := strings.TrimSpace(u.DisplayName); n != defaultName && n != u.Phone {
		a.Name = n
	}
	members, err := s.members.FindMembershipsByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		if m.Role != domain.OrganizationRoleOwner && m.Role != domain.OrganizationRoleAdmin && m.Role != domain.OrganizationRoleManager {
			continue
		}
		stores, err := s.stores.FindByOrganizationID(ctx, m.OrganizationID)
		if err != nil {
			return nil, err
		}
		if a.OrganizationID != "" && len(stores) == 0 {
			continue
		}
		org, err := s.orgs.FindByID(ctx, m.OrganizationID)
		if err != nil {
			return nil, err
		}
		a.OrganizationID, a.Business, a.HasShop = m.OrganizationID, org.DisplayName, len(stores) > 0
		if a.HasShop {
			break
		}
	}
	return a, nil
}

// CheckName tidies a name typed in a chat and refuses what is not one.
func CheckName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	letters := 0
	for _, r := range name {
		if r > 127 || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			letters++
		}
	}
	lower := strings.ToLower(name)
	if letters < 2 || len([]rune(name)) > 80 || strings.HasPrefix(name, "@@") || strings.Contains(lower, "http") || strings.Contains(lower, "www.") {
		return "", ErrName
	}
	return name, nil
}

// SetName names the account of a buyer.
func (s *Service) SetName(ctx context.Context, userID, name string) error {
	name, err := CheckName(name)
	if err != nil {
		return err
	}
	u, err := s.user(ctx, userID)
	if err != nil {
		return err
	}
	u.DisplayName = name
	return s.users.Update(ctx, u)
}

// RegisterSupplier registers the business with the person as owner, and its shop with it.
func (s *Service) RegisterSupplier(ctx context.Context, userID, business, area, activity string) error {
	business, err := CheckName(business)
	if err != nil {
		return err
	}
	u, err := s.user(ctx, userID)
	if err != nil {
		return err
	}
	contact := ""
	if u.DisplayName != defaultName && u.DisplayName != u.Phone {
		contact = u.DisplayName
	}
	// The registration opens the shop in the same transaction, as it does for the website.
	_, err = s.reg.Start(ctx, userID, supplieronboarding.Details{
		LegalName: business, Phone: u.Phone, City: area, ContactName: contact,
		Sectors: []string{activity}, Capabilities: activity, ServiceAreas: []string{area},
	})
	return err
}

// OpenShop opens the shop of a business that has none yet.
func (s *Service) OpenShop(ctx context.Context, userID string) error {
	a, err := s.Account(ctx, userID)
	if err != nil {
		return err
	}
	if a.OrganizationID == "" || a.HasShop {
		return nil
	}
	org, err := s.orgs.FindByID(ctx, a.OrganizationID)
	if err != nil {
		return err
	}
	phone := org.Phone
	if phone == "" {
		phone = a.Phone
	}
	area := ""
	if org.City != nil {
		area = *org.City
	}
	return s.openShop(ctx, userID, a.OrganizationID, a.Business, phone, area)
}

func (s *Service) openShop(ctx context.Context, userID, organizationID, name, phone, area string) error {
	store := domain.NewStore(organizationID, name, domain.ShopSlug(name), "CD", phone)
	if area != "" {
		store.City = &area
	}
	return s.shops.CreateStore(ctx, userID, store)
}
