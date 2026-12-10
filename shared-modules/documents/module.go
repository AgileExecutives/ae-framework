package documents

import (
	"context"
	"fmt"
	"os"
	"strings"

	templateServices "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/AgileExecutives/ae-framework/shared-modules/documents/entities"
	repo "github.com/AgileExecutives/ae-framework/shared-modules/documents/repo"
	"github.com/AgileExecutives/ae-framework/shared-modules/documents/routes"
	"github.com/AgileExecutives/ae-framework/shared-modules/documents/services"
	"github.com/AgileExecutives/ae-framework/shared-modules/documents/services/storage"
	"github.com/redis/go-redis/v9"
)

// CoreModule implements the core.Module interface for the documents module
type CoreModule struct {
	documentService *services.DocumentService
	pdfService      *services.PDFService
	documentRoutes  *routes.DocumentRoutes
	pdfRoutes       *routes.PDFRoutes
	redisClient     *redis.Client
	minioStorage    storage.DocumentStorage
	templateService *templateServices.TemplateService // From templates module
}

// NewCoreModule creates a new documents module instance
func NewCoreModule() *CoreModule {
	return &CoreModule{}
}

func mockMinIOEnabled() bool {
	for _, name := range []string{"MOCK_MINIO", "MOCK_DOCUMENT_STORAGE", "MOCK_DOCUMENTS_BACKEND"} {
		if strings.EqualFold(strings.TrimSpace(os.Getenv(name)), "true") ||
			strings.EqualFold(strings.TrimSpace(os.Getenv(name)), "1") ||
			strings.EqualFold(strings.TrimSpace(os.Getenv(name)), "mock") {
			return true
		}
	}

	backend := strings.ToLower(strings.TrimSpace(os.Getenv("DOCUMENT_STORAGE_BACKEND")))
	return backend == "mock" || backend == "inmemory" || backend == "memory"
}

func getEnv(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func (m *CoreModule) ensureMinIOStorage() error {
	if m.minioStorage != nil {
		return nil
	}
	if mockMinIOEnabled() {
		m.minioStorage = storage.NewMockMinIOStorage()
		return nil
	}

	useSSL := strings.EqualFold(os.Getenv("MINIO_USE_SSL"), "true")
	minioConfig := storage.MinIOConfig{
		Endpoint:        getEnv("MINIO_ENDPOINT", "localhost:9000"),
		AccessKeyID:     getEnv("MINIO_ACCESS_KEY", "minioadmin"),
		SecretAccessKey: getEnv("MINIO_SECRET_KEY", "minioadmin123"),
		UseSSL:          useSSL,
		Region:          getEnv("MINIO_REGION", "us-east-1"),
	}

	minioStorage, err := storage.NewMinIOStorage(minioConfig)
	if err != nil {
		return err
	}
	m.minioStorage = minioStorage
	return nil
}

// Name returns the module name
func (m *CoreModule) Name() string {
	return "documents"
}

// Version returns the module version
func (m *CoreModule) Version() string {
	return "1.0.0"
}

// Dependencies returns module dependencies
func (m *CoreModule) Dependencies() []string {
	return []string{"user", "templates"} // Depends on user (base) module for auth and templates for template service
}

// Initialize sets up the module with dependencies
func (m *CoreModule) Initialize(ctx core.ModuleContext) error {
	// Initialize MinIO storage
	if err := m.ensureMinIOStorage(); err != nil {
		return err
	}

	// Initialize Redis client
	m.redisClient = redis.NewClient(&redis.Options{
		Addr:     "localhost:6379",
		Password: "redis123",
		DB:       0,
	})

	// Test Redis connection
	if err := m.redisClient.Ping(context.Background()).Err(); err != nil {
		ctx.Logger.Warn("Redis connection failed:", err)
	}

	// Get template service from registry (injected by templates module)
	if service, ok := ctx.Services.Get("template_service"); ok {
		if templateSvc, ok := service.(*templateServices.TemplateService); ok {
			m.templateService = templateSvc
		}
	}

	// Initialize services (prefer repo-backed service)
	gormRepo := repo.NewGormDocumentRepo(ctx.DB)
	m.documentService = services.NewDocumentServiceWithRepo(gormRepo, m.minioStorage)

	// PDF service no longer needs template service - orchestration happens in handler
	if m.pdfService == nil {
		m.pdfService = services.NewPDFServiceWithRepo(gormRepo, m.minioStorage)
	}

	// Initialize routes
	m.documentRoutes = routes.NewDocumentRoutes(m.documentService)
	m.pdfRoutes = routes.NewPDFRoutes(m.pdfService, m.templateService)

	return nil
}

// Start starts the module
func (m *CoreModule) Start(ctx context.Context) error {
	return nil
}

// Stop stops the module
func (m *CoreModule) Stop(ctx context.Context) error {
	if m.redisClient != nil {
		return m.redisClient.Close()
	}
	return nil
}

// Entities returns the list of entities for database migration
func (m *CoreModule) Entities() []core.Entity {
	return []core.Entity{
		entities.NewDocumentEntity(),
	}
}

// Routes returns the list of route handlers for this module
func (m *CoreModule) Routes() []core.RouteProvider {
	providers := []core.RouteProvider{}
	if m.documentRoutes != nil {
		providers = append(providers, m.documentRoutes)
	}
	if m.pdfRoutes != nil {
		providers = append(providers, m.pdfRoutes)
	}
	return providers
}

// EventHandlers returns event handlers for the module
func (m *CoreModule) EventHandlers() []core.EventHandler {
	return []core.EventHandler{
		&tenantCreatedHandler{module: m},
	}
}

// tenantCreatedHandler reacts to tenant.created events and ensures the
// tenant's MinIO bucket exists by writing a small initialization object.
type tenantCreatedHandler struct {
	module *CoreModule
}

func (h *tenantCreatedHandler) EventType() string { return "tenant.created" }

func (h *tenantCreatedHandler) Priority() int { return 0 }

func (h *tenantCreatedHandler) Handle(event interface{}) error {
	// Extract tenant id from payload. We expect a uint or numeric type.
	var tid uint
	switch v := event.(type) {
	case uint:
		tid = v
	case int:
		tid = uint(v)
	case int64:
		tid = uint(v)
	case float64:
		tid = uint(v)
	default:
		return nil // unknown payload; ignore
	}

	// Ensure storage present
	if h.module.minioStorage == nil {
		return nil
	}

	// Create a small init object to force bucket creation
	req := storage.StoreRequest{
		Bucket:      fmt.Sprintf("tenant-%04d", tid),
		Key:         ".tenant-init",
		Data:        []byte(fmt.Sprintf("Tenant %d initialized", tid)),
		ContentType: "text/plain",
		Metadata: map[string]string{
			"tenant-id": fmt.Sprintf("%d", tid),
		},
	}

	// Use background context for startup-time handler
	ctx := context.Background()
	_, err := h.module.minioStorage.Store(ctx, req)
	if err != nil {
		h.module.templateService = h.module.templateService // noop to use module reference
		return err
	}
	return nil
}

// Middleware returns middleware providers
func (m *CoreModule) Middleware() []core.MiddlewareProvider {
	return []core.MiddlewareProvider{}
}

// Services returns service providers
func (m *CoreModule) Services() []core.ServiceProvider {
	return []core.ServiceProvider{
		&documentServiceProvider{module: m},
		&pdfServiceProvider{module: m},
		&documentStorageProvider{module: m},
	}
}

// documentServiceProvider exposes the Document service via the service registry
type documentServiceProvider struct {
	module *CoreModule
}

func (p *documentServiceProvider) ServiceName() string {
	return "document_service"
}

func (p *documentServiceProvider) ServiceInterface() interface{} {
	return (*services.DocumentService)(nil)
}

func (p *documentServiceProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	// Ensure storage is ready
	if err := p.module.ensureMinIOStorage(); err != nil {
		return nil, err
	}

	// Create Document service if not already present
	if p.module.documentService == nil {
		gormRepo := repo.NewGormDocumentRepo(ctx.DB)
		p.module.documentService = services.NewDocumentServiceWithRepo(gormRepo, p.module.minioStorage)
	}

	return p.module.documentService, nil
}

// pdfServiceProvider exposes the PDF service via the service registry
type pdfServiceProvider struct {
	module *CoreModule
}

func (p *pdfServiceProvider) ServiceName() string {
	return "pdf_service"
}

func (p *pdfServiceProvider) ServiceInterface() interface{} {
	return (*services.PDFService)(nil)
}

func (p *pdfServiceProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	// Ensure storage is ready
	if err := p.module.ensureMinIOStorage(); err != nil {
		return nil, err
	}

	// Create PDF service if not already present
	if p.module.pdfService == nil {
		gormRepo := repo.NewGormDocumentRepo(ctx.DB)
		p.module.pdfService = services.NewPDFServiceWithRepo(gormRepo, p.module.minioStorage)
	}

	return p.module.pdfService, nil
}

// documentStorageProvider exposes the MinIO storage via the service registry
type documentStorageProvider struct {
	module *CoreModule
}

func (p *documentStorageProvider) ServiceName() string {
	return "document-storage"
}

func (p *documentStorageProvider) ServiceInterface() interface{} {
	return (*storage.DocumentStorage)(nil)
}

func (p *documentStorageProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	// Ensure storage is ready
	if err := p.module.ensureMinIOStorage(); err != nil {
		return nil, err
	}

	return p.module.minioStorage, nil
}

// SwaggerPaths returns Swagger documentation paths
func (m *CoreModule) SwaggerPaths() []string {
	return []string{}
}
