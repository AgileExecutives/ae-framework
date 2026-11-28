package user

import (
	"context"
	"fmt"

	internalTenantSvc "github.com/AgileExecutives/ae-framework/serverbase/internal/services"
	basedocs "github.com/AgileExecutives/ae-framework/serverbase/modules/base/docs"
	baseRepo "github.com/AgileExecutives/ae-framework/serverbase/modules/base/repo"
	baseServices "github.com/AgileExecutives/ae-framework/serverbase/modules/base/services"
	templateServices "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	userContracts "github.com/AgileExecutives/ae-framework/serverbase/modules/user/contracts"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/user/entities"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/user/events"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/user/handlers"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/user/middleware"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/user/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/repos"
	settingsentities "github.com/AgileExecutives/ae-framework/serverbase/pkg/settings/entities"
)

// UserModule provides core authentication, user management, and contact functionality
type UserModule struct {
	authHandlers         *handlers.AuthHandlers
	contactHandlers      *handlers.ContactHandlers
	healthHandlers       *handlers.HealthHandlers
	userSettingsHandlers *handlers.UserSettingsHandlers
	userSettingsService  *baseServices.UserSettingsService
	authService          *services.AuthService
	contactService       *services.ContactService
	eventHandlers        *events.BaseEventHandlers
	authMiddleware       *middleware.AuthMiddleware
	moduleContext        core.ModuleContext
}

// NewUserModule creates a new user module instance
func NewUserModule() core.Module {
	return &UserModule{}
}

func (m *UserModule) Name() string {
	return "user"
}

func (m *UserModule) Version() string {
	return "1.0.0"
}

func (m *UserModule) Dependencies() []string {
	return []string{}
}

func (m *UserModule) Initialize(ctx core.ModuleContext) error {
	ctx.Logger.Info("Initializing user module...")
	m.moduleContext = ctx
	// Wire a GORM-backed user repository via the centralized GormRepoFactory
	rf := repos.NewGormRepoFactory(ctx.DB)
	userRepo := rf.UserRepo()
	tenantRepo := rf.TenantRepo()
	m.authService = services.NewAuthServiceWithRepo(userRepo, tenantRepo, rf.NewsletterRepo(), rf.TokenBlacklistRepo(), ctx.Logger)
	// Prefer the shared TenantService registered by bootstrap. It emits
	// tenant.created, which this module handles after all modules initialize.
	var tenantSvc *internalTenantSvc.TenantService
	if svcRaw, ok := ctx.Services.Get("tenant_service"); ok {
		if ts, ok := svcRaw.(*internalTenantSvc.TenantService); ok {
			tenantSvc = ts
		}
	}
	if tenantSvc == nil {
		tenantSvc = internalTenantSvc.NewTenantService(tenantRepo, nil)
		if ctx.EventBus != nil {
			tenantSvc.SetEventBus(ctx.EventBus)
		}
	}
	m.authService.SetTenantService(tenantSvc)
	m.authService.SetEventBus(ctx.EventBus)
	m.authHandlers = handlers.NewAuthHandlers(ctx, m.authService, ctx.Logger)
	contactRepo := rf.ContactRepo()
	m.contactService = services.NewContactServiceWithRepo(contactRepo, ctx.Logger)
	m.contactHandlers = handlers.NewContactHandlers(ctx, m.contactService, ctx.Logger)
	m.healthHandlers = handlers.NewHealthHandlers(ctx, ctx.Logger)
	// Wire user settings service + handlers (GORM-backed repo)
	m.userSettingsService = baseServices.NewUserSettingsService(baseRepo.NewGormUserSettingsRepo(ctx.DB))
	m.userSettingsHandlers = handlers.NewUserSettingsHandlers(ctx, ctx.Logger)
	m.eventHandlers = events.NewBaseEventHandlers(ctx.EventBus, ctx.Logger)
	m.authMiddleware = middleware.NewAuthMiddleware(ctx, ctx.Logger)

	// Register pre-generated swagger docs (same handler set as the base module).
	if ctx.DocRegistry != nil {
		ctx.DocRegistry.RegisterDoc(m.Name(), basedocs.SwaggerInfobase.ReadDoc())
	}

	ctx.Logger.Info("User module initialized successfully")
	return nil
}

func (m *UserModule) Start(ctx context.Context) error {
	if m.authHandlers != nil && m.moduleContext.ModuleRegistry != nil {
		m.authHandlers.SetModuleRegistry(m.moduleContext.ModuleRegistry)
		m.moduleContext.Logger.Info("User module started - auth handlers configured with module registry for template seeding")
	} else {
		m.moduleContext.Logger.Warn("User module started - module registry not available for template seeding")
	}
	return nil
}

func (m *UserModule) Stop(ctx context.Context) error {
	return nil
}

func (m *UserModule) Entities() []core.Entity {
	return []core.Entity{
		entities.NewUserEntity(),
		entities.NewTenantEntity(),
		entities.NewContactEntity(),
		entities.NewNewsletterEntity(),
		entities.NewTokenBlacklistEntity(),
		entities.NewUserSettingsEntity(),
		settingsentities.NewSettingDefinitionEntity(),
		settingsentities.NewSettingEntity(),
	}
}

func (m *UserModule) Routes() []core.RouteProvider {
	return []core.RouteProvider{
		handlers.NewAuthRoutes(m.authHandlers),
		handlers.NewContactRoutes(m.contactHandlers),
		handlers.NewUserSettingsRoutes(m.userSettingsHandlers),
		handlers.NewHealthRoutes(m.healthHandlers),
	}
}

func (m *UserModule) EventHandlers() []core.EventHandler {
	return []core.EventHandler{
		events.NewTenantCreatedHandler(m.moduleContext),
		events.NewUserCreatedHandler(m.eventHandlers),
		events.NewUserLoginHandler(m.eventHandlers),
		events.NewContactFormSubmittedHandler(m.eventHandlers),
	}
}

func (m *UserModule) Services() []core.ServiceProvider {
	return []core.ServiceProvider{
		services.NewAuthServiceProvider(m.authService),
		services.NewContactServiceProvider(m.contactService),
	}
}

func (m *UserModule) Middleware() []core.MiddlewareProvider {
	return []core.MiddlewareProvider{
		middleware.NewAuthMiddlewareProvider(m.authMiddleware),
	}
}

func (m *UserModule) SwaggerPaths() []string {
	return []string{
		"./modules/user/handlers",
		"./modules/user/entities",
	}
}

// RegisterContracts implements the optional contract registration capability
// for the user module. It is invoked during bootstrapping for each tenant.
func (m *UserModule) RegisterContracts(ctx core.ModuleContext, tenantID uint) error {
	registrar := templateServices.NewContractRegistrar(ctx.DB)
	for _, contractName := range []string{"welcome-contract.json", "password_reset-contract.json"} {
		content, err := userContracts.Files.ReadFile(contractName)
		if err != nil {
			return fmt.Errorf("read embedded user contract %s: %w", contractName, err)
		}
		if err := registrar.RegisterContractFromBytes(tenantID, m.Name(), contractName, content); err != nil {
			return fmt.Errorf("register user contract %s for tenant %d: %w", contractName, tenantID, err)
		}
	}
	return nil
}
