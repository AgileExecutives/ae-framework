package email

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/AgileExecutives/ae-framework/serverbase/modules/email/entities"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/email/events"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/email/handlers"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/email/repo"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/email/services"
	templateEntities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	templateServices "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	documentEntities "github.com/AgileExecutives/ae-framework/shared-modules/documents/entities"
	documentServices "github.com/AgileExecutives/ae-framework/shared-modules/documents/services"
	documentStorage "github.com/AgileExecutives/ae-framework/shared-modules/documents/services/storage"
)

// EmailModule represents the email module
type EmailModule struct {
	emailEntity   *entities.EmailEntity
	emailHandler  *handlers.EmailHandler
	publicHandler *handlers.PublicEmailRoutes
	emailService  *services.EmailService
	eventHandlers []core.EventHandler
}

// NewEmailModule creates a new email module instance
func NewEmailModule() *EmailModule {
	return &EmailModule{}
}

// Name returns the module name
func (m *EmailModule) Name() string { return "email" }

// Version returns the module version
func (m *EmailModule) Version() string { return "1.0.0" }

// Description returns the module description
func (m *EmailModule) Description() string { return "Email management and notification system" }

// Dependencies returns the module dependencies
func (m *EmailModule) Dependencies() []string { return []string{} }

// Initialize initializes the email module
func (m *EmailModule) Initialize(ctx core.ModuleContext) error {
	ctx.Logger.Info("Initializing Email module...")

	m.emailEntity = entities.NewEmailEntity()
	m.emailService = services.NewEmailService()
	emailRepo := repo.NewGormEmailRepo(ctx.DB)
	m.emailHandler = handlers.NewEmailHandler(emailRepo, m.emailService)
	m.publicHandler = handlers.NewPublicEmailRoutes(m.emailHandler)

	m.eventHandlers = []core.EventHandler{
		events.NewEmailSentHandler(ctx.DB),
		events.NewEmailFailedHandler(ctx.DB, ctx.Logger),
	}

	if ctx.DocRegistry != nil {
		ctx.DocRegistry.RegisterDoc(m.Name(), EmailSwaggerJSON)
	}

	ctx.Logger.Info("Email module initialized successfully")
	return nil
}

// Start starts the email module
func (m *EmailModule) Start(ctx context.Context) error { return nil }

// Stop stops the email module
func (m *EmailModule) Stop(ctx context.Context) error { return nil }

// Entities returns core entities
func (m *EmailModule) Entities() []core.Entity { return []core.Entity{m.emailEntity} }

// Routes returns route providers
func (m *EmailModule) Routes() []core.RouteProvider {
	return []core.RouteProvider{m.emailHandler, m.publicHandler}
}

// EventHandlers returns event handlers
func (m *EmailModule) EventHandlers() []core.EventHandler { return m.eventHandlers }

// Services returns module services
func (m *EmailModule) Services() []core.ServiceProvider {
	return []core.ServiceProvider{
		&EmailServiceProvider{module: m},
	}
}

// Middleware returns middleware providers
func (m *EmailModule) Middleware() []core.MiddlewareProvider { return []core.MiddlewareProvider{} }

// SwaggerPaths returns swagger paths
func (m *EmailModule) SwaggerPaths() []string { return []string{} }

// EmailServiceProvider provides the email service
type EmailServiceProvider struct{ module *EmailModule }

func (p *EmailServiceProvider) ServiceName() string           { return "email-service" }
func (p *EmailServiceProvider) ServiceInterface() interface{} { return p.module.emailService }
func (p *EmailServiceProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	if p.module.emailService == nil {
		p.module.emailService = services.NewEmailService()
	}
	return p.module.emailService, nil
}

func (m *EmailModule) seedNotificationTemplates(ctx core.ModuleContext, tenantID uint) error {
	if ctx.DB == nil {
		return nil
	}
	var count int64
	if err := ctx.DB.Model(&templateEntities.Template{}).
		Where("tenant_id = ? AND module = ? AND template_key = ?", tenantID, "notification", "subscription_notification").
		Count(&count).Error; err != nil {
		return fmt.Errorf("check notification template: %w", err)
	}
	if count > 0 {
		return nil
	}

	fileName := "subscription_notification.html"
	candidates := []string{
		filepath.Join("startupseed", "email_templates", fileName),
		filepath.Join("..", "backend", "startupseed", "email_templates", fileName),
		filepath.Join("..", "..", "unburdy", "backend", "startupseed", "email_templates", fileName),
	}
	content, err := readEmailTemplateFile(candidates)
	if err != nil {
		return nil
	}
	storageKey := "templates/" + fileName
	var storage documentStorage.DocumentStorage
	var documents *documentServices.DocumentService
	if ctx.Services != nil {
		if raw, ok := ctx.Services.Get("document-storage"); ok {
			storage, _ = raw.(documentStorage.DocumentStorage)
		}
		if raw, ok := ctx.Services.Get("document_service"); ok {
			documents, _ = raw.(*documentServices.DocumentService)
		}
	}
	if documents != nil {
		document, storeErr := documents.StoreDocument(context.Background(), tenantID, 1, documentEntities.StoreDocumentRequest{
			DocumentType:  "template",
			ReferenceType: "template",
			FileName:      fileName,
			Path:          storageKey,
			Content:       content,
			ContentType:   "text/html",
			Metadata:      map[string]string{"tenant_id": fmt.Sprintf("%d", tenantID), "kind": "template", "module": "notification"},
			Tags:          []string{"template", "notification"},
		})
		if storeErr != nil {
			return fmt.Errorf("store notification template: %w", storeErr)
		}
		storageKey = document.StorageKey
	} else if storage != nil {
		if _, storeErr := storage.Store(context.Background(), documentStorage.StoreRequest{
			Bucket:      fmt.Sprintf("tenant-%04d", tenantID),
			Key:         storageKey,
			Data:        content,
			ContentType: "text/html",
			Metadata:    map[string]string{"tenant_id": fmt.Sprintf("%d", tenantID), "kind": "template", "module": "notification"},
		}); storeErr != nil {
			return fmt.Errorf("store notification template: %w", storeErr)
		}
	}
	subject := "Subscription Update"
	template := templateEntities.Template{
		TenantID:     tenantID,
		Module:       "notification",
		TemplateKey:  "subscription_notification",
		Channel:      templateEntities.ChannelEmail,
		TemplateType: "email",
		Name:         "Subscription Notification",
		Description:  "Email sent for subscription-related notifications",
		Subject:      &subject,
		StorageKey:   storageKey,
		Version:      1,
		IsActive:     true,
		IsDefault:    true,
	}
	if err := ctx.DB.Create(&template).Error; err != nil {
		return fmt.Errorf("create notification template: %w", err)
	}
	ctx.DB.Model(&documentEntities.Document{}).
		Where("tenant_id = ? AND storage_key = ?", tenantID, storageKey).
		Updates(map[string]interface{}{"reference_type": "template", "reference_id": template.ID})
	return nil
}

func readEmailTemplateFile(paths []string) ([]byte, error) {
	for _, path := range paths {
		if content, err := os.ReadFile(path); err == nil {
			return content, nil
		}
	}
	return nil, fmt.Errorf("email template content not found")
}

// RegisterContracts registers module-local email contracts found under modules/email/contracts
func (m *EmailModule) RegisterContracts(ctx core.ModuleContext, tenantID uint) error {
	registrar := templateServices.NewContractRegistrar(ctx.DB)
	contractsDir := filepath.Join("modules", "email", "contracts")
	files, err := os.ReadDir(contractsDir)
	if err != nil {
		files = nil
	}
	if files != nil {
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			if strings.HasSuffix(f.Name(), ".json") {
				if err := registrar.RegisterContractFromFile(tenantID, "email", filepath.Join(contractsDir, f.Name())); err != nil {
					return err
				}
			}
		}
	}
	subscriptionContract := []byte(`{"template_key":"subscription_notification","module":"notification","channel":"EMAIL","variable_schema":{"type":"object","properties":{"recipient_name":{"type":"string"},"notification_text":{"type":"string"}}},"default_sample_data":{"recipient_name":"Test User","notification_text":"Your subscription was updated"}}`)
	if err := registrar.RegisterContractFromBytes(tenantID, "notification", "subscription_notification-contract.json", subscriptionContract); err != nil {
		return err
	}
	return m.seedNotificationTemplates(ctx, tenantID)
}
