package invoice

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	templateentities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	templateServices "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	documentEntities "github.com/AgileExecutives/ae-framework/shared-modules/documents/entities"
	documentServices "github.com/AgileExecutives/ae-framework/shared-modules/documents/services"
	documentStorage "github.com/AgileExecutives/ae-framework/shared-modules/documents/services/storage"
	"github.com/AgileExecutives/ae-framework/shared-modules/invoice/entities"
	"github.com/AgileExecutives/ae-framework/shared-modules/invoice/handlers"
	repo "github.com/AgileExecutives/ae-framework/shared-modules/invoice/repo"
	"github.com/AgileExecutives/ae-framework/shared-modules/invoice/routes"
	"github.com/AgileExecutives/ae-framework/shared-modules/invoice/services"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// CoreModule implements the core.Module interface for the invoice module
type CoreModule struct {
	invoiceService *services.InvoiceService
	invoiceHandler *handlers.InvoiceHandler
	invoiceRoutes  *routes.InvoiceRoutes
}

// NewCoreModule creates a new invoice module instance
func NewCoreModule() *CoreModule {
	return &CoreModule{}
}

// Name returns the module name
func (m *CoreModule) Name() string {
	return "invoice"
}

// Version returns the module version
func (m *CoreModule) Version() string {
	return "1.0.0"
}

// Dependencies returns module dependencies
func (m *CoreModule) Dependencies() []string {
	return []string{"user"} // Depends on user (base) module for auth and database
}

// Initialize sets up the module with dependencies
func (m *CoreModule) Initialize(ctx core.ModuleContext) error {
	// Initialize service
	gormRepo := repo.NewGormInvoiceRepo(ctx.DB)
	m.invoiceService = services.NewInvoiceServiceWithRepo(gormRepo)

	// Initialize handler
	m.invoiceHandler = handlers.NewInvoiceHandler(m.invoiceService)

	// Initialize routes
	m.invoiceRoutes = routes.NewInvoiceRoutes(m.invoiceHandler)

	return nil
}

// Start starts the module
func (m *CoreModule) Start(ctx context.Context) error {
	return nil
}

// Stop stops the module
func (m *CoreModule) Stop(ctx context.Context) error {
	return nil
}

// Entities returns the list of entities for database migration
func (m *CoreModule) Entities() []core.Entity {
	return []core.Entity{
		entities.NewInvoiceEntity(),
		entities.NewInvoiceItemEntity(),
	}
}

// Routes returns the list of route handlers for this module
func (m *CoreModule) Routes() []core.RouteProvider {
	providers := []core.RouteProvider{}
	if m.invoiceRoutes != nil {
		providers = append(providers, m.invoiceRoutes)
	}
	return providers
}

// EventHandlers returns event handlers for the module
func (m *CoreModule) EventHandlers() []core.EventHandler {
	return []core.EventHandler{}
}

// Middleware returns middleware providers
func (m *CoreModule) Middleware() []core.MiddlewareProvider {
	return []core.MiddlewareProvider{}
}

// Services returns service providers
func (m *CoreModule) Services() []core.ServiceProvider {
	return []core.ServiceProvider{}
}

// SwaggerPaths returns Swagger documentation paths
func (m *CoreModule) SwaggerPaths() []string {
	return []string{}
}

// RegisterContracts registers invoice module contracts from shared-modules/invoice/contracts
func (m *CoreModule) RegisterContracts(ctx core.ModuleContext, tenantID uint) error {
	registrar := templateServices.NewContractRegistrar(ctx.DB)

	// Try multiple paths to handle different working directories
	possibleDirs := []string{
		filepath.Join("..", "shared-modules", "invoice", "contracts"),
		filepath.Join("shared-modules", "invoice", "contracts"),
	}

	for _, contractsDir := range possibleDirs {
		files, err := os.ReadDir(contractsDir)
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() {
				continue
			}
			if strings.HasSuffix(f.Name(), ".json") {
				if err := registrar.RegisterContractFromFile(tenantID, "invoice", filepath.Join(contractsDir, f.Name())); err != nil {
					return err
				}
			}
		}
		break
	}
	storageKey := "server-test/templates/invoice.html"
	candidates := []string{
		filepath.Join("server-test", "templates", "invoice.html"),
		filepath.Join("..", "server-test", "templates", "invoice.html"),
		filepath.Join("..", "..", "server-test", "templates", "invoice.html"),
		filepath.Join("..", "backend", "startupseed", "pdf_templates", "invoice.html"),
		filepath.Join("..", "backend", "startupseed", "pdf_templates", "std_invoice.html"),
		filepath.Join("..", "..", "unburdy", "backend", "startupseed", "pdf_templates", "invoice.html"),
	}
	for _, candidate := range candidates {
		content, readErr := os.ReadFile(candidate)
		if readErr != nil {
			continue
		}
		key := "templates/invoice.html"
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
				FileName:      "invoice.html",
				Path:          key,
				Content:       content,
				ContentType:   "text/html",
				Metadata:      map[string]string{"tenant_id": fmt.Sprintf("%d", tenantID), "kind": "template", "module": "invoice"},
				Tags:          []string{"template", "invoice"},
			})
			if storeErr == nil {
				storageKey = document.StorageKey
			}
		} else if storage != nil {
			if _, storeErr := storage.Store(context.Background(), documentStorage.StoreRequest{
				Bucket:      fmt.Sprintf("tenant-%04d", tenantID),
				Key:         key,
				Data:        content,
				ContentType: "text/html",
				Metadata:    map[string]string{"tenant_id": fmt.Sprintf("%d", tenantID), "kind": "template", "module": "invoice"},
			}); storeErr == nil {
				storageKey = key
			}
		}
		break
	}
	template := templateentities.Template{
		TenantID: tenantID, Module: "invoice", TemplateKey: "invoice",
		Channel: templateentities.ChannelPDF, Name: "Invoice PDF",
		Description: "Default invoice PDF template",
		StorageKey:  storageKey,
		Version:     1, IsActive: true, IsDefault: true,
		Variables:    datatypes.JSON([]byte(`["Customer","InvoiceData","OrganizationData"]`)),
		SampleData:   datatypes.JSON([]byte(`{"Customer":{"Name":"Test Customer"},"InvoiceData":{"InvoiceNumber":"INV-2024-001","Total":1000},"OrganizationData":{"Name":"Test Organization"}}`)),
		TemplateType: "pdf",
	}
	var existing templateentities.Template
	err := ctx.DB.Where("tenant_id = ? AND module = ? AND template_key = ?", tenantID, "invoice", "invoice").First(&existing).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if err := ctx.DB.Create(&template).Error; err != nil {
			return fmt.Errorf("create invoice default template: %w", err)
		}
		ctx.DB.Model(&documentEntities.Document{}).
			Where("tenant_id = ? AND storage_key = ?", tenantID, template.StorageKey).
			Updates(map[string]interface{}{"reference_type": "template", "reference_id": template.ID})
	} else if err != nil {
		return fmt.Errorf("look up invoice default template: %w", err)
	}
	return nil
}

// GetInvoiceService returns the invoice service instance
func (m *CoreModule) GetInvoiceService() *services.InvoiceService {
	return m.invoiceService
}
