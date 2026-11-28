package services

import (
	"context"
	"fmt"
	"strconv"

	"github.com/AgileExecutives/ae-framework/serverbase/internal/models"
	tenantrepo "github.com/AgileExecutives/ae-framework/serverbase/modules/tenant/repo"
	userrepo "github.com/AgileExecutives/ae-framework/serverbase/modules/user/repo"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
)

// AuthService provides authentication related services
// TenantCreator defines the subset of TenantService required by AuthService.
type TenantCreator interface {
	CreateTenant(ctx context.Context, req models.TenantCreateRequest) (*models.Tenant, error)
}

type AuthService struct {
	userRepo       userrepo.UserRepo
	tenantRepo     tenantrepo.TenantRepo
	newsletterRepo userrepo.NewsletterRepo
	tokenRepo      userrepo.TokenBlacklistRepo
	logger         core.Logger
	tenantService  TenantCreator
	eventBus       core.EventBus
}

// NewAuthServiceWithRepo creates an AuthService backed by module-local repos.
func NewAuthServiceWithRepo(userR userrepo.UserRepo, tenantR tenantrepo.TenantRepo, newsletterR userrepo.NewsletterRepo, tokenR userrepo.TokenBlacklistRepo, logger core.Logger) *AuthService {
	return &AuthService{userRepo: userR, tenantRepo: tenantR, newsletterRepo: newsletterR, tokenRepo: tokenR, logger: logger}
}

// Backwards compatible constructor - kept for compatibility (wraps repo not provided).
func NewAuthService(db interface{}, logger core.Logger) *AuthService {
	// If a DB was provided, a repository adapter will be created by the module.
	return &AuthService{userRepo: nil, logger: logger}
}

// FindByEmail looks up a user by email.
func (s *AuthService) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	if s.userRepo == nil {
		return nil, nil
	}
	return s.userRepo.FindByEmail(ctx, email)
}

// FindByID looks up a user by numeric id.
func (s *AuthService) FindByID(ctx context.Context, id uint) (*models.User, error) {
	if s.userRepo == nil {
		return nil, nil
	}
	return s.userRepo.FindByID(ctx, id)
}

// FindByUsernameOrEmail looks up a user by username or email (login convenience).
func (s *AuthService) FindByUsernameOrEmail(ctx context.Context, identifier string) (*models.User, error) {
	if s.userRepo == nil {
		return nil, nil
	}
	return s.userRepo.FindByUsernameOrEmail(ctx, identifier)
}

// SaveUser saves the user entity via repository.
func (s *AuthService) SaveUser(ctx context.Context, u *models.User) error {
	if s.userRepo == nil {
		return nil
	}
	isNew := u.ID == 0
	if err := s.userRepo.Save(ctx, u); err != nil {
		return err
	}
	if isNew && s.eventBus != nil {
		payload := map[string]interface{}{
			"user_id":   strconv.FormatUint(uint64(u.ID), 10),
			"email":     u.Email,
			"tenant_id": strconv.FormatUint(uint64(u.TenantID), 10),
		}
		if err := s.eventBus.Publish("user.created", payload); err != nil {
			return fmt.Errorf("publish user.created event: %w", err)
		}
	}
	return nil
}

// SaveNewsletter persists a newsletter subscription via the user repo.
func (s *AuthService) SaveNewsletter(ctx context.Context, n *models.Newsletter) error {
	if s.newsletterRepo == nil {
		return fmt.Errorf("newsletter repo not provided to AuthService")
	}
	return s.newsletterRepo.SaveNewsletter(ctx, n)
}

// BlacklistToken persists a token blacklist entry via the user repo.
func (s *AuthService) BlacklistToken(ctx context.Context, tb *models.TokenBlacklist) error {
	if s.tokenRepo == nil {
		return fmt.Errorf("token blacklist repo not provided to AuthService")
	}
	return s.tokenRepo.SaveTokenBlacklist(ctx, tb)
}

// FindTenantByID looks up a tenant by numeric id using the injected TenantRepo.
func (s *AuthService) FindTenantByID(ctx context.Context, id uint) (*models.Tenant, error) {
	if s.tenantRepo == nil {
		return nil, nil
	}
	return s.tenantRepo.FindByID(ctx, id)
}

// FindTenantByName performs a name-based lookup (tenant names are not guaranteed unique,
// but used here to detect conflicts during signup flow).
func (s *AuthService) FindTenantByName(ctx context.Context, name string) (*models.Tenant, error) {
	if s.tenantRepo == nil {
		return nil, nil
	}
	tenants, err := s.tenantRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range tenants {
		if t.Name == name {
			return &t, nil
		}
	}
	return nil, nil
}

// ListTenantSlugs returns all tenant slugs to help ensure unique slug generation.
func (s *AuthService) ListTenantSlugs(ctx context.Context) ([]string, error) {
	if s.tenantRepo == nil {
		return nil, nil
	}
	tenants, err := s.tenantRepo.List(ctx)
	if err != nil {
		return nil, err
	}
	slugs := make([]string, 0, len(tenants))
	for _, t := range tenants {
		slugs = append(slugs, t.Slug)
	}
	return slugs, nil
}

// CreateTenant delegates tenant creation to the tenant repo.
func (s *AuthService) CreateTenant(ctx context.Context, t *models.Tenant) error {
	// If a higher-level TenantService is available, prefer it so tenant
	// creation logic (buckets, side-effects) is centralized.
	if s.tenantService != nil {
		req := models.TenantCreateRequest{CustomerID: t.CustomerID, Name: t.Name, Slug: t.Slug}
		created, err := s.tenantService.CreateTenant(ctx, req)
		if err != nil {
			return err
		}
		// propagate created ID back to the provided tenant pointer
		t.ID = created.ID
		return nil
	}
	if s.tenantRepo == nil {
		return nil
	}
	return s.tenantRepo.Save(ctx, t)
}

// SetTenantService allows wiring an internal TenantService so AuthService
// delegates tenant creation to the centralized implementation.
func (s *AuthService) SetTenantService(ts TenantCreator) {
	s.tenantService = ts
}

// SetEventBus allows the auth service to publish lifecycle events through
// the framework event bus.
func (s *AuthService) SetEventBus(eventBus core.EventBus) {
	s.eventBus = eventBus
}

type AuthServiceProvider struct{ service *AuthService }

func NewAuthServiceProvider(service *AuthService) core.ServiceProvider {
	return &AuthServiceProvider{service: service}
}

func (p *AuthServiceProvider) ServiceName() string           { return "auth" }
func (p *AuthServiceProvider) ServiceInterface() interface{} { return (*AuthService)(nil) }
func (p *AuthServiceProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	return p.service, nil
}
