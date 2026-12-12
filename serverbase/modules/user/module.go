package user

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"

	internalTenantSvc "github.com/AgileExecutives/ae-framework/serverbase/internal/services"
	basedocs "github.com/AgileExecutives/ae-framework/serverbase/modules/base/docs"
	baseRepo "github.com/AgileExecutives/ae-framework/serverbase/modules/base/repo"
	baseServices "github.com/AgileExecutives/ae-framework/serverbase/modules/base/services"
	templateEntities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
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
	documentEntities "github.com/AgileExecutives/ae-framework/shared-modules/documents/entities"
	documentServices "github.com/AgileExecutives/ae-framework/shared-modules/documents/services"
	documentStorage "github.com/AgileExecutives/ae-framework/shared-modules/documents/services/storage"
	"gorm.io/datatypes"
)

//go:embed templates/*.html
var templateFiles embed.FS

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
	for _, contractName := range []string{
		"welcome-contract.json",
		"password_reset-contract.json",
		"email_verification-contract.json",
		"user_invitation-contract.json",
	} {
		content, err := userContracts.Files.ReadFile(contractName)
		if err != nil {
			return fmt.Errorf("read embedded user contract %s: %w", contractName, err)
		}
		if err := registrar.RegisterContractFromBytes(tenantID, m.Name(), contractName, content); err != nil {
			return fmt.Errorf("register user contract %s for tenant %d: %w", contractName, tenantID, err)
		}
	}
	return m.seedUserTemplates(ctx, tenantID)
}

func (m *UserModule) seedUserTemplates(ctx core.ModuleContext, tenantID uint) error {
	if ctx.DB == nil {
		return nil
	}
	if !ctx.DB.Migrator().HasTable(&templateEntities.Template{}) {
		return nil
	}

	var organization struct{ ID uint }
	var organizationID *uint
	if ctx.DB.Migrator().HasTable("organizations") {
		if err := ctx.DB.Table("organizations").Select("id").
			Where("tenant_id = ?", tenantID).Order("id ASC").Take(&organization).Error; err == nil && organization.ID > 0 {
			organizationID = &organization.ID
		}
	}

	specs := []struct {
		key       string
		name      string
		subject   string
		fileName  string
		variables datatypes.JSON
		sample    datatypes.JSON
	}{
		{
			key: "welcome", name: "Welcome Email", subject: "Welcome to our service",
			fileName:  "welcome.html",
			variables: datatypes.JSON([]byte(`["FirstName","LastName","OrganizationName","Email","Username","PlanName","LoginURL","ActivationLink"]`)),
			sample:    datatypes.JSON([]byte(`{"FirstName":"Test","LastName":"User","OrganizationName":"Server Test Organization","Email":"test@example.com","Username":"test-user","PlanName":"Professional","LoginURL":"http://localhost:5173/login","ActivationLink":"http://localhost:5173/activate"}`)),
		},
		{
			key: "password_reset", name: "Password Reset Email", subject: "Reset your password",
			fileName:  "password_reset.html",
			variables: datatypes.JSON([]byte(`["RecipientName","CompanyName","AppName","ResetURL","SupportEmail","FirstName","LastName","ResetLink","ExpirationTime"]`)),
			sample:    datatypes.JSON([]byte(`{"RecipientName":"Test User","CompanyName":"Unburdy","AppName":"Unburdy","ResetURL":"http://localhost:5173/reset","SupportEmail":"support@example.com","FirstName":"Test","LastName":"User","ResetLink":"http://localhost:5173/reset","ExpirationTime":"24 hours"}`)),
		},
		{
			key: "email_verification", name: "Email Verification", subject: "Verify Your Email Address",
			fileName:  "email_verification.html",
			variables: datatypes.JSON([]byte(`["FirstName","OrganizationName","Email","Username","VerificationURL","VerificationCode"]`)),
			sample:    datatypes.JSON([]byte(`{"FirstName":"Test","OrganizationName":"Server Test Organization","Email":"test@example.com","Username":"test-user","VerificationURL":"http://localhost:5173/verify","VerificationCode":"123456"}`)),
		},
		{
			key: "user_invitation", name: "User Invitation", subject: "You've Been Invited",
			fileName:  "user_invitation.html",
			variables: datatypes.JSON([]byte(`["InviterName","InviterEmail","InviterRole","OrganizationName","UserRole","PlanName","InvitedEmail","InvitationURL","PersonalMessage"]`)),
			sample:    datatypes.JSON([]byte(`{"InviterName":"Test Admin","InviterEmail":"admin@example.com","InviterRole":"Administrator","OrganizationName":"Server Test Organization","UserRole":"User","PlanName":"Professional","InvitedEmail":"invitee@example.com","InvitationURL":"http://localhost:5173/invite","PersonalMessage":"Welcome to our team"}`)),
		},
	}

	var storage documentStorage.DocumentStorage
	var documentService *documentServices.DocumentService
	if ctx.Services != nil {
		if raw, ok := ctx.Services.Get("document-storage"); ok {
			storage, _ = raw.(documentStorage.DocumentStorage)
		}
		if raw, ok := ctx.Services.Get("document_service"); ok {
			documentService, _ = raw.(*documentServices.DocumentService)
		}
	}

	for _, spec := range specs {
		var count int64
		if err := ctx.DB.Model(&templateEntities.Template{}).
			Where("tenant_id = ? AND module = ? AND template_key = ?", tenantID, m.Name(), spec.key).
			Count(&count).Error; err != nil {
			return fmt.Errorf("check user template %s: %w", spec.key, err)
		}
		if count > 0 {
			continue
		}

		contentCandidates := []string{
			filepath.Join("server-test", "templates", spec.fileName),
			filepath.Join("..", "server-test", "templates", spec.fileName),
			filepath.Join("..", "..", "server-test", "templates", spec.fileName),
			filepath.Join("startupseed", "email_templates", spec.fileName),
			filepath.Join("..", "backend", "startupseed", "email_templates", spec.fileName),
			filepath.Join("..", "..", "unburdy", "backend", "startupseed", "email_templates", spec.fileName),
		}
		var content []byte
		for _, candidate := range contentCandidates {
			if data, err := os.ReadFile(candidate); err == nil {
				content = data
				break
			}
		}
		if len(content) == 0 {
			if data, err := templateFiles.ReadFile(filepath.ToSlash(filepath.Join("templates", spec.fileName))); err == nil {
				content = data
			}
		}
		if len(content) == 0 {
			return fmt.Errorf("seed user template %s: content file %s not found", spec.key, spec.fileName)
		}

		storageKey := filepath.ToSlash(filepath.Join("templates", spec.fileName))
		if documentService != nil {
			document, err := documentService.StoreDocument(context.Background(), tenantID, 1, documentEntities.StoreDocumentRequest{
				OrganizationID: organizationID,
				DocumentType:   "template",
				ReferenceType:  "template",
				FileName:       spec.fileName,
				Path:           storageKey,
				Content:        content,
				ContentType:    "text/html",
				Metadata:       map[string]string{"tenant_id": fmt.Sprintf("%d", tenantID), "kind": "template"},
				Tags:           []string{"template"},
			})
			if err != nil {
				return fmt.Errorf("store user template %s: %w", spec.key, err)
			}
			storageKey = document.StorageKey
		} else if storage != nil {
			_, err := storage.Store(context.Background(), documentStorage.StoreRequest{
				Bucket:      fmt.Sprintf("tenant-%04d", tenantID),
				Key:         storageKey,
				Data:        content,
				ContentType: "text/html",
				Metadata:    map[string]string{"tenant_id": fmt.Sprintf("%d", tenantID), "kind": "template"},
			})
			if err != nil {
				return fmt.Errorf("store user template %s: %w", spec.key, err)
			}
		}

		subject := spec.subject
		templateRecord := templateEntities.Template{
			TenantID:       tenantID,
			OrganizationID: organizationID,
			Module:         m.Name(),
			TemplateKey:    spec.key,
			Channel:        templateEntities.ChannelEmail,
			Name:           spec.name,
			Description:    "Default " + spec.name,
			StorageKey:     storageKey,
			Version:        1,
			IsActive:       true,
			IsDefault:      true,
			Variables:      spec.variables,
			SampleData:     spec.sample,
			Subject:        &subject,
			TemplateType:   "email",
		}
		if err := ctx.DB.Create(&templateRecord).Error; err != nil {
			return fmt.Errorf("create user template %s: %w", spec.key, err)
		}
		if ctx.DB.Migrator().HasTable(&documentEntities.Document{}) {
			ctx.DB.Model(&documentEntities.Document{}).
				Where("tenant_id = ? AND storage_key = ?", tenantID, storageKey).
				Updates(map[string]interface{}{
					"organization_id": organizationID,
					"reference_type":  "template",
					"reference_id":    templateRecord.ID,
				})
		}
	}
	return nil
}
