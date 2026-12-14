package bootstrap

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/AgileExecutives/ae-framework/serverbase/internal/models"
	orgrepo "github.com/AgileExecutives/ae-framework/serverbase/internal/organizations/repo"
	orgservices "github.com/AgileExecutives/ae-framework/serverbase/internal/organizations/services"
	internalTenantSvc "github.com/AgileExecutives/ae-framework/serverbase/internal/services"
	templateServices "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	userservices "github.com/AgileExecutives/ae-framework/serverbase/modules/user/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/auth"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/config"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/database"
	pkgMiddleware "github.com/AgileExecutives/ae-framework/serverbase/pkg/middleware"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/repos"
	settings "github.com/AgileExecutives/ae-framework/serverbase/pkg/settings"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/startup"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/utils"

	// internalHandlers removed — modules register internal handlers themselves
	// pdfServices removed — PDF handler is provided via internal handlers/modules
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/swagger"
	saasmodels "github.com/AgileExecutives/ae-framework/shared-modules/saas-base/models"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// Application represents the main application
type Application struct {
	config   *config.Config
	registry core.ModuleRegistry
	context  core.ModuleContext
	server   *gin.Engine
	httpSrv  *http.Server
	logger   core.Logger
}

// NewApplication creates a new application instance
func NewApplication(cfg config.Config) *Application {
	appLogger := core.NewLoggerWithSettings(core.LogSettings{
		Level:    cfg.Logging.Level,
		SQL:      cfg.Logging.SQL,
		HTTP:     cfg.Logging.HTTP,
		EventBus: cfg.Logging.EventBus,
	})
	cfg.Database.LogLevel = cfg.Logging.Level
	cfg.Database.LogSQL = cfg.Logging.SQL
	return &Application{
		config:   &cfg,
		registry: core.NewModuleRegistry(),
		logger:   appLogger,
	}
}

// RegisterModule registers a module with the application
func (app *Application) RegisterModule(module core.Module) error {
	app.logger.Info("Registering module", "name", module.Name(), "version", module.Version())
	return app.registry.Register(module)
}

// Initialize initializes the application and all modules
func (app *Application) Initialize() error {
	app.logger.Info("Initializing application...")

	// 1. Initialize core services (creates DocRegistry and injects into context)
	if err := app.initializeCoreServices(); err != nil {
		return fmt.Errorf("failed to initialize core services: %w", err)
	}

	// 2. Initialize modules – each module that has pre-generated swagger docs calls
	//    ctx.DocRegistry.RegisterDoc() inside its Initialize method.
	app.logger.Info("Initializing modules...")
	if err := app.registry.InitializeAll(app.context); err != nil {
		return fmt.Errorf("failed to initialize modules: %w", err)
	}

	// 2.5. Merge all module swagger docs into one combined spec and register it
	//      so ginSwagger serves the full API at /swagger/index.html.
	app.logger.Info("Merging swagger documentation from all modules...")
	docReg := app.context.DocRegistry.(*swagger.Registry)
	if err := swagger.MergeAndRegister(docReg, swagger.ServerInfo{
		Title:       app.config.Swagger.Title,
		Description: app.config.Swagger.Description,
		Version:     app.config.Swagger.Version,
		Host:        app.config.Server.Host + ":" + app.config.Server.Port,
		BasePath:    "/api/v1",
		Schemes:     []string{"http", "https"},
	}); err != nil {
		app.logger.Warn("Swagger merge failed (docs may be incomplete):", err)
	} else {
		n := len(docReg.Docs())
		app.logger.Info("Swagger documentation merged", "module_count", n)
	}
	// Mount swagger UI pointing at the merged spec.
	app.server.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler,
		ginSwagger.InstanceName(swagger.MergedSpecName)))

	// 3. Run migrations (includes all module entities)
	app.logger.Info("Running database migrations...")
	if err := app.runMigrations(); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	app.logger.Info("Application initialization completed")
	return nil
}

// Start starts the application and all modules
func (app *Application) Start(ctx context.Context) error {
	app.logger.Info("Starting application...")

	if err := app.startModulesAndSeed(ctx); err != nil {
		return err
	}

	// Setup HTTP server
	addr := app.config.Server.Host + ":" + app.config.Server.Port
	app.httpSrv = &http.Server{
		Addr:         addr,
		Handler:      app.server,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// Setup graceful shutdown
	go app.setupGracefulShutdown()

	app.logger.Info("Server starting", "address", addr)
	app.logger.Info("Health check available", "url", fmt.Sprintf("http://%s/api/v1/health", addr))
	app.logger.Info("API documentation", "url", fmt.Sprintf("http://%s/swagger/index.html", addr))

	if err := app.httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("failed to start HTTP server: %w", err)
	}

	return nil
}

// startModulesAndSeed starts the event system and all modules before seeding
// an empty database. Tenant creation during seeding therefore follows the
// normal TenantService path and publishes tenant.created to every subscribed
// module.
func (app *Application) startModulesAndSeed(ctx context.Context) error {
	if err := app.context.EventBus.Start(ctx); err != nil {
		return fmt.Errorf("failed to start event bus: %w", err)
	}

	if err := app.registry.StartAll(ctx); err != nil {
		return fmt.Errorf("failed to start modules: %w", err)
	}

	isEmpty, err := app.isDatabaseEmpty()
	if err != nil {
		return fmt.Errorf("check whether database is empty: %w", err)
	}
	if !isEmpty {
		app.logger.Info("Database already contains tenants; skipping startup seed")
		if err := app.registerContracts(); err != nil {
			return fmt.Errorf("failed to reconcile contracts for existing database: %w", err)
		}
		return nil
	}

	app.logger.Info("Database is empty; seeding startup data...")
	if err := app.seedDatabase(); err != nil {
		return fmt.Errorf("failed to seed database: %w", err)
	}

	if err := app.registerContracts(); err != nil {
		return fmt.Errorf("failed to register contracts after startup seed: %w", err)
	}
	return nil
}

// isDatabaseEmpty treats the absence of tenants as an empty application
// database. Migrations create schema rows, so checking all physical tables
// would incorrectly report a newly-migrated database as non-empty.
func (app *Application) isDatabaseEmpty() (bool, error) {
	var tenantCount int64
	if err := app.context.DB.Model(&models.Tenant{}).Count(&tenantCount).Error; err != nil {
		return false, err
	}
	return tenantCount == 0, nil
}

// Stop stops the application and all modules
func (app *Application) Stop(ctx context.Context) error {
	app.logger.Info("Stopping application...")

	// Stop HTTP server
	if app.httpSrv != nil {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := app.httpSrv.Shutdown(shutdownCtx); err != nil {
			app.logger.Error("HTTP server shutdown error", "error", err)
		}
	}

	// Stop modules
	if err := app.registry.StopAll(ctx); err != nil {
		app.logger.Error("Failed to stop modules", "error", err)
		return err
	}

	// Stop event bus
	if err := app.context.EventBus.Stop(ctx); err != nil {
		app.logger.Error("Failed to stop event bus", "error", err)
	}

	app.logger.Info("Application stopped")
	return nil
}

// GetModuleMetadata returns metadata for all registered modules
func (app *Application) GetModuleMetadata() []core.ModuleMetadata {
	return app.registry.GetMetadata()
}

// GetServiceRegistry returns the service registry
func (app *Application) GetServiceRegistry() core.ServiceRegistry {
	return app.context.Services
}

// DB returns the database connection
func (app *Application) DB() *gorm.DB {
	return app.context.DB
}

// initializeCoreServices initializes core application services
func (app *Application) initializeCoreServices() error {
	// Set Gin mode
	gin.SetMode(app.config.Server.Mode)

	// Set JWT secret
	auth.SetJWTSecret(app.config.JWT.Secret)

	// Database
	db, err := database.ConnectWithAutoCreate(app.config.Database, app.logger)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}

	// Router with core middleware
	router := gin.New()
	router.Use(
		app.httpLoggerMiddleware(),
		gin.Recovery(),
		app.corsMiddleware(),
		app.securityMiddleware(),
	)

	// Swagger documentation is mounted AFTER modules initialise (and their docs are
	// merged). See the Initialize() method where MergeAndRegister is called and
	// ginSwagger.WrapHandler is registered using swagger.MergedSpecName.

	// Setup miscellaneous static file routes (favicon, robots.txt, etc.)
	app.setupStaticMiscRoutes(router)

	// ✅ Auth routes now handled by modular base module
	// app.setupInternalAuthRoutes(router, db, *app.config)

	// Event Bus
	eventBus := core.NewEventBusWithLogger(app.logger)

	// Auth Service
	authService := &authServiceAdapter{
		jwtSecret:    app.config.JWT.Secret,
		db:           db,
		singleTenant: app.config.Server.SingleTenant,
		logger:       app.logger,
	}

	// Token Service - shared JWT token service for all modules
	tokenService := auth.NewTokenService(app.config.JWT.Secret)

	// Service Registry
	services := core.NewServiceRegistry()

	// Register a central TenantService so modules can attach post-create hooks
	// during their Initialize() without creating their own isolated instances.
	// This ensures tenant creation performed during seeding will invoke module
	// hooks and trigger tenant-scoped seeding.
	{
		rf := repos.NewGormRepoFactory(db)
		tenantSvc := internalTenantSvc.NewTenantService(rf.TenantRepo(), nil)
		if eventBus != nil {
			tenantSvc.SetEventBus(eventBus)
		}
		// Ignore registration error if already registered (unlikely here).
		_ = services.Register("tenant_service", tenantSvc)
	}

	// Doc registry – collects per-module swagger JSON during module Initialize.
	docRegistry := swagger.NewRegistry()

	// Create module context
	app.context = core.ModuleContext{
		DB:             db,
		Router:         router,
		EventBus:       eventBus,
		Config:         app.config,
		Logger:         app.logger,
		Services:       services,
		Auth:           authService,
		TokenService:   tokenService,
		ModuleRegistry: app.registry,
		DocRegistry:    docRegistry,
	}

	app.server = router

	// Settings system is provided via a module; modules should register
	// their own routes during Initialize(). Do not auto-initialize here.
	return nil
}

// setupInternalAuthRoutes removed — routes are registered by modules instead.

// runMigrations runs database migrations for all registered module entities
func (app *Application) runMigrations() error {
	// Run migrations in dependency order resolved by the ModuleRegistry so
	// modules that depend on others have their tables created afterward.
	order, err := app.registry.GetInitializationOrder()
	if err != nil {
		return fmt.Errorf("failed to compute module init order: %w", err)
	}

	totalEntities := 0
	type appliedMigration struct {
		Version string `gorm:"primaryKey"`
	}
	if err := app.context.DB.AutoMigrate(&appliedMigration{}); err != nil {
		return fmt.Errorf("failed to initialize migration registry: %w", err)
	}
	for _, moduleName := range order {
		mod, ok := app.registry.Get(moduleName)
		if !ok {
			continue
		}
		moduleEntities := mod.Entities()
		if len(moduleEntities) == 0 {
			continue
		}
		app.logger.Info("Migrating module entities", "module", moduleName, "count", len(moduleEntities))
		models := make([]interface{}, 0, len(moduleEntities))
		for _, e := range moduleEntities {
			if m := e.GetModel(); m != nil {
				models = append(models, m)
			}
			for _, migration := range e.GetMigrations() {
				var count int64
				if err := app.context.DB.Model(&appliedMigration{}).
					Where("version = ?", migration.Version()).Count(&count).Error; err != nil {
					return fmt.Errorf("failed to check migration %s: %w", migration.Version(), err)
				}
				if count > 0 {
					continue
				}
				if err := app.context.DB.Transaction(func(tx *gorm.DB) error {
					if err := migration.Up(tx); err != nil {
						return err
					}
					return tx.Create(&appliedMigration{Version: migration.Version()}).Error
				}); err != nil {
					return fmt.Errorf("failed to run migration %s: %w", migration.Version(), err)
				}
				app.logger.Info("Database migration applied", "module", moduleName, "version", migration.Version())
			}
		}
		if len(models) == 0 {
			continue
		}
		if err := app.context.DB.AutoMigrate(models...); err != nil {
			return fmt.Errorf("failed to migrate entities for module %s: %w", moduleName, err)
		}
		totalEntities += len(models)
	}

	if totalEntities > 0 {
		app.logger.Info("Entity migrations completed", "modules", len(order), "entities", totalEntities)
	} else {
		app.logger.Info("No entities to migrate")
	}

	return nil
}

// registerContracts registers all template contracts from modules
func (app *Application) registerContracts() error {
	app.logger.Info("Registering template contracts...")
	if err := startup.RegisterAllContracts(app.context); err != nil {
		app.logger.Error("Failed to register contracts", "error", err)
		return err
	}
	app.logger.Info("Template contracts registered successfully")
	return nil
}

const startupSeedSuperAdminRole = "super-admin"

// seedDatabase seeds the configured initial admin user.
func (app *Application) seedDatabase() error {
	adminEmail := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if adminEmail == "" {
		adminEmail = strings.TrimSpace(os.Getenv("ADMIN_USER"))
	}
	if adminEmail == "" {
		adminEmail = "testuser@unburdy.de"
	}
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if adminPassword == "" {
		adminPassword = "newpass123"
	}

	plan := saasmodels.Plan{}
	err := app.context.DB.Where("slug = ?", "admin").First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		plan = saasmodels.Plan{
			Name: "Default Admin Plan", Slug: "admin",
			Description: "Default Admin Plan", Price: 0, Currency: "EUR",
			InvoicePeriod: "monthly", MaxUsers: 100, MaxClients: 100,
			Features: `{"tier":"admin"}`, Active: false,
		}
		if err := app.context.DB.Create(&plan).Error; err != nil {
			return fmt.Errorf("seed default admin plan: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("look up default admin plan: %w", err)
	}

	var customer saasmodels.Customer
	err = app.context.DB.Where("email = ?", adminEmail).First(&customer).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		customer = saasmodels.Customer{
			Name: "Admin", Email: adminEmail, PlanID: plan.ID,
			TenantID: 1, Status: "active", Active: true,
		}
		if err := app.context.DB.Create(&customer).Error; err != nil {
			return fmt.Errorf("seed admin customer: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("look up admin customer: %w", err)
	}

	tenantRaw, ok := app.context.Services.Get("tenant_service")
	if !ok {
		return fmt.Errorf("tenant_service is not registered")
	}
	tenantService, ok := tenantRaw.(*internalTenantSvc.TenantService)
	if !ok {
		return fmt.Errorf("tenant_service has unexpected type %T", tenantRaw)
	}

	tenantName := strings.TrimSpace(os.Getenv("TENANT_NAME"))
	if tenantName == "" {
		tenantName = "Admin Tenant"
	}
	tenantSlug := utils.GenerateSlug(tenantName)
	var tenant models.Tenant
	err = app.context.DB.Where("slug = ?", tenantSlug).First(&tenant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		created, err := tenantService.CreateTenantWithoutBucket(context.Background(), models.TenantCreateRequest{
			CustomerID: customer.ID,
			Name:       tenantName,
			Slug:       tenantSlug,
		})
		if err != nil {
			return fmt.Errorf("seed tenant via TenantService: %w", err)
		}
		tenant = *created
	} else if err != nil {
		return fmt.Errorf("look up seeded tenant: %w", err)
	}

	var organization models.Organization
	err = app.context.DB.Where("tenant_id = ?", tenant.ID).First(&organization).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		orgRepo := orgrepo.NewGormOrganizationRepo(app.context.DB)
		orgSvc := orgservices.NewOrganizationServiceWithRepo(orgRepo)
		created, err := orgSvc.CreateOrganization(models.CreateOrganizationRequest{
			Name:  tenantName,
			Email: adminEmail,
		}, tenant.ID)
		if err != nil {
			return fmt.Errorf("seed organization via OrganizationService: %w", err)
		}
		organization = *created
	} else if err != nil {
		return fmt.Errorf("look up seeded organization: %w", err)
	}

	var user models.User
	err = app.context.DB.Where("email = ?", adminEmail).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		authRaw, ok := app.context.Services.Get("auth")
		if !ok {
			return fmt.Errorf("auth service is not registered")
		}
		authService, ok := authRaw.(*userservices.AuthService)
		if !ok {
			return fmt.Errorf("auth service has unexpected type %T", authRaw)
		}
		adminName := strings.TrimSpace(os.Getenv("ADMIN_NAME"))
		if adminName == "" {
			adminName = "Testuser"
		}
		firstName, lastName := seedAdminName(adminName)
		username := strings.TrimSpace(strings.Split(adminEmail, "@")[0])
		if username == "" {
			username = "admin"
		}
		passwordHash, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash seeded admin password: %w", err)
		}
		now := time.Now()
		user = models.User{
			Username: username, Email: adminEmail, PasswordHash: string(passwordHash),
			FirstName: firstName, LastName: lastName,
			TenantID: tenant.ID, OrganizationID: organization.ID,
			Role: startupSeedSuperAdminRole, Active: true, EmailVerified: true,
			EmailVerifiedAt: &now,
		}
		if err := authService.SaveUser(context.Background(), &user); err != nil {
			return fmt.Errorf("seed admin user via AuthService: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("look up seeded admin user: %w", err)
	}

	app.logger.Info("Initial seed completed",
		"tenant_id", tenant.ID,
		"organization_id", organization.ID,
		"admin_email", adminEmail,
	)
	return nil
}

func seedAdminName(name string) (string, string) {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "Admin", "User"
	}
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

// ensureInitialTenantAndOrganization makes sure a tenant with ID 1 and an
// organization with ID 1 exist. It's conservative: if the records already
// exist nothing is changed. This keeps the initial admin seed consistent.
func (app *Application) ensureInitialTenantAndOrganization() error {
	db := app.context.DB

	var t models.Tenant
	if err := db.First(&t, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Prefer using a centrally-registered TenantService (registered
			// during initializeCoreServices). This allows modules to attach
			// post-create hooks during their Initialize() and ensures those
			// hooks run when the initial tenant is created during seeding.
			var tenantSvc *internalTenantSvc.TenantService
			if svcRaw, ok := app.context.Services.Get("tenant_service"); ok {
				if ts, ok := svcRaw.(*internalTenantSvc.TenantService); ok {
					tenantSvc = ts
				}
			}

			// Fallback: create a local TenantService if none registered
			if tenantSvc == nil {
				rf := repos.NewGormRepoFactory(db)
				tenantSvc = internalTenantSvc.NewTenantService(rf.TenantRepo(), nil)
				if app.context.EventBus != nil {
					tenantSvc.SetEventBus(app.context.EventBus)
				}
			}

			req := models.TenantCreateRequest{CustomerID: 1, Name: "Default Tenant", Slug: "default"}
			created, err := tenantSvc.CreateTenantWithoutBucket(context.Background(), req)
			if err != nil {
				return fmt.Errorf("create default tenant via TenantService: %w", err)
			}
			t = *created
			app.logger.Info("Created default tenant via TenantService", "id", t.ID)

			// Note: post-create hooks registered by modules should have been
			// attached to the central TenantService and thus executed by the
			// call above. Additionally, the TenantService publishes
			// "tenant.created" on the EventBus which modules can subscribe to.
		} else {
			return fmt.Errorf("lookup tenant id=1: %w", err)
		}
	}

	var o models.Organization
	if err := db.First(&o, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Prefer using the OrganizationService so any template copying or
			// related initialization happens consistently.
			orgRepo := orgrepo.NewGormOrganizationRepo(db)
			orgSvc := orgservices.NewOrganizationServiceWithRepo(orgRepo)
			// If a template service is available in the app service registry,
			// plug it in so CreateOrganization can copy templates.
			if svc, ok := app.context.Services.Get("template_service"); ok {
				if templateSvc, ok := svc.(*templateServices.TemplateService); ok {
					orgSvc.SetTemplateService(templateSvc)
				}
			}

			// Ensure organization service has template and settings services wired
			if svc, ok := app.context.Services.Get("template_service"); ok {
				if templateSvc, ok := svc.(*templateServices.TemplateService); ok {
					orgSvc.SetTemplateService(templateSvc)
				}
			}
			// Try to get settings service from registry; if not present, create a local one
			if svc, ok := app.context.Services.Get("settings_service"); ok {
				if settingsSrv, ok := svc.(*settings.SettingsSystem); ok {
					orgSvc.SetSettingsService(settingsSrv.Service)
				}
			} else {
				if ss, serr := settings.NewSettingsSystem(db); serr == nil {
					orgSvc.SetSettingsService(ss.Service)
				}
			}

			req := models.CreateOrganizationRequest{Name: "Default Organization"}
			created, err := orgSvc.CreateOrganization(req, t.ID)
			if err != nil {
				return fmt.Errorf("create default organization via service: %w", err)
			}
			o = *created
			app.logger.Info("Created default organization via OrganizationService", "id", o.ID, "tenant", o.TenantID)
		} else {
			return fmt.Errorf("lookup organization id=1: %w", err)
		}
	}

	return nil
}

// corsMiddleware adds CORS headers
type categoryWriter struct {
	logger core.Logger
}

func (w categoryWriter) Write(p []byte) (int, error) {
	w.logger.With("category", "http").Info(string(bytes.TrimSpace(p)))
	return len(p), nil
}

func (app *Application) httpLoggerMiddleware() gin.HandlerFunc {
	if !app.config.Logging.HTTP {
		return gin.LoggerWithWriter(io.Discard)
	}
	return gin.LoggerWithConfig(gin.LoggerConfig{
		Output: categoryWriter{logger: app.logger},
	})
}

func (app *Application) corsMiddleware() gin.HandlerFunc {
	return gin.HandlerFunc(func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Credentials", "true")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Header("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	})
}

// securityMiddleware adds security headers
func (app *Application) securityMiddleware() gin.HandlerFunc {
	return gin.HandlerFunc(func(c *gin.Context) {
		c.Header("X-Frame-Options", "DENY")
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-XSS-Protection", "1; mode=block")
		c.Next()
	})
}

// setupStaticMiscRoutes sets up routes for static miscellaneous files (favicon, robots.txt, etc.)
func (app *Application) setupStaticMiscRoutes(router *gin.Engine) {
	// Serve favicon
	router.StaticFile("/favicon.ico", "./statics/images/favicon.ico")
}

// setupGracefulShutdown sets up graceful shutdown handling
func (app *Application) setupGracefulShutdown() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	<-c
	app.logger.Info("Received shutdown signal")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := app.Stop(ctx); err != nil {
		app.logger.Error("Error during shutdown", "error", err)
		os.Exit(1)
	}
}

// authServiceAdapter adapts the existing auth package to the core.AuthService interface
type authServiceAdapter struct {
	jwtSecret    string
	db           *gorm.DB
	singleTenant bool
	logger       core.Logger
}

func (a *authServiceAdapter) getLogger() core.Logger {
	if a.logger != nil {
		return a.logger
	}
	return core.NewLogger()
}

func (a *authServiceAdapter) ValidateToken(token string) (interface{}, error) {
	return auth.ValidateJWT(token)
}

func (a *authServiceAdapter) GenerateToken(user interface{}) (string, error) {
	// This would need to be implemented based on your existing auth logic
	return "", fmt.Errorf("not implemented")
}

func (a *authServiceAdapter) GetCurrentUser(c *gin.Context) (interface{}, error) {
	// This would need to be implemented based on your existing auth logic
	return nil, fmt.Errorf("not implemented")
}

func (a *authServiceAdapter) RequireAuth() gin.HandlerFunc {
	// Build a ModuleContext wrapper for the DB so we can reuse module-style middleware
	return pkgMiddleware.AuthMiddlewareWithOptions(core.ModuleContext{DB: a.db, Logger: a.getLogger()}, pkgMiddleware.AuthOptions{SingleTenant: a.singleTenant})
}

func (a *authServiceAdapter) RequireRole(roles ...string) gin.HandlerFunc {
	return pkgMiddleware.RequireRole(roles...)
}

// GetDB returns the database instance
func (app *Application) GetDB() *gorm.DB {
	return app.context.DB
}

// GetRouter returns the Gin router instance
func (app *Application) GetRouter() *gin.Engine {
	return app.server
}
