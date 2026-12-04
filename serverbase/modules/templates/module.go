package templates

// Package templates provides a lightweight templates module used by tests and
// optionally by apps that want an in-process templates provider.
import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	baseAPI "github.com/AgileExecutives/ae-framework/serverbase/api"
	"github.com/AgileExecutives/ae-framework/serverbase/module"
	templatedocs "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/docs"
	templateentities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/models"
	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// NewTemplatesModule returns a minimal module that exposes template endpoints
// under /templates. It keeps an in-memory store suitable for the test harness.
func NewTemplatesModule() core.Module {
	return module.NewAdapterModule("templates", "0.1.0", []string{},
		module.WithEntities(&templateEntity{}, &templateContractEntity{}),
		module.WithRoutes(&templatesRouteProvider{}),
		module.WithServices(
			&templateServiceProvider{},
			&contractRegistrarProvider{},
		),
		module.WithInit(func(ctx core.ModuleContext) error {
			// Register generated swagger docs so /templates appears in the merged spec.
			if ctx.DocRegistry != nil {
				ctx.DocRegistry.RegisterDoc("templates", templatedocs.SwaggerInfo.ReadDoc())
			}
			// Ensure tables exist but do not seed tenant-scoped template rows here.
			// Per-tenant template seeding happens via RegisterContracts callback
			// (invoked by the tenant post-create hook or startup bootstrap).
			return ensureStandardTemplates(ctx.DB)
		}),
		// Register contracts and per-tenant templates when a tenant is created.
		module.WithContractRegistration(func(ctx core.ModuleContext, tenantID uint) error {
			return registerTemplatesForTenant(ctx, tenantID)
		}),
	)
}

type templateEntity struct{}

func (e *templateEntity) TableName() string               { return "templates" }
func (e *templateEntity) GetModel() interface{}           { return &templateentities.Template{} }
func (e *templateEntity) GetMigrations() []core.Migration { return []core.Migration{} }

type templateContractEntity struct{}

func (e *templateContractEntity) TableName() string               { return "template_contracts" }
func (e *templateContractEntity) GetModel() interface{}           { return &templateentities.TemplateContract{} }
func (e *templateContractEntity) GetMigrations() []core.Migration { return []core.Migration{} }

func ensureStandardTemplates(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	if err := db.AutoMigrate(&templateentities.Template{}, &templateentities.TemplateContract{}); err != nil {
		return fmt.Errorf("migrate template tables: %w", err)
	}
	// Do not create tenant-scoped template rows here. Per-tenant seeding
	// happens in `RegisterContractsForTenant` via the module's
	// RegisterContracts callback.

	// Template contracts are registered per-tenant during startup using the
	// centralized contract registration logic. Do not seed tenant-scoped
	// `template_contracts` rows here (they would be tenantless/zero-valued).
	// Modules that own contracts should implement `RegisterContracts` or
	// provide contract files under `modules/*/contracts` or
	// `shared-modules/*/contracts` so `RegisterAllContracts` can register
	// them for each tenant.
	return nil
}

// registerTemplatesForTenant ensures the standard templates exist for the
// given tenant. It is invoked as part of per-tenant contract registration.
func registerTemplatesForTenant(ctx core.ModuleContext, tenantID uint) error {
	db := ctx.DB
	if db == nil {
		return nil
	}

	seedTemplates := []templateentities.Template{
		{
			TenantID:     tenantID,
			Module:       "user",
			TemplateKey:  "welcome",
			Channel:      templateentities.ChannelEmail,
			Name:         "Welcome Email",
			Description:  "Default welcome email",
			StorageKey:   "templates/welcome.html",
			Version:      1,
			IsActive:     true,
			IsDefault:    true,
			Variables:    datatypes.JSON([]byte(`["FirstName","LastName","OrganizationName"]`)),
			SampleData:   datatypes.JSON([]byte(`{"FirstName":"Test","LastName":"User","OrganizationName":"Server Test Organization"}`)),
			TemplateType: "email",
			Subject:      strPtr("Welcome to our service"),
		},
		{
			TenantID:     tenantID,
			Module:       "user",
			TemplateKey:  "password_reset",
			Channel:      templateentities.ChannelEmail,
			Name:         "Password Reset Email",
			Description:  "Default password reset email",
			StorageKey:   "templates/password_reset.html",
			Version:      1,
			IsActive:     true,
			IsDefault:    true,
			Variables:    datatypes.JSON([]byte(`["FirstName","ResetURL"]`)),
			SampleData:   datatypes.JSON([]byte(`{"FirstName":"Test","ResetURL":"http://localhost:5173/reset"}`)),
			TemplateType: "email",
			Subject:      strPtr("Reset your password"),
		},
		{
			TenantID: tenantID, Module: "booking", TemplateKey: "booking_confirmation",
			Channel: templateentities.ChannelEmail, Name: "Booking Confirmation Email",
			Description: "Default booking confirmation email",
			StorageKey:  "server-test/templates/booking_confirmation.html",
			Version:     1, IsActive: true, IsDefault: true,
			Variables:    datatypes.JSON([]byte(`["CustomerFirstName","CustomerLastName","ServiceName","BookingReference","TotalAmount","Currency"]`)),
			SampleData:   datatypes.JSON([]byte(`{"CustomerFirstName":"Test","CustomerLastName":"Customer","ServiceName":"Test Service","BookingReference":"BK-2024-001","TotalAmount":100,"Currency":"EUR"}`)),
			TemplateType: "email",
		},
		{
			TenantID: tenantID, Module: "invoice", TemplateKey: "invoice",
			Channel: templateentities.ChannelPDF, Name: "Invoice PDF",
			Description: "Default invoice PDF template",
			StorageKey:  "server-test/templates/invoice.html",
			Version:     1, IsActive: true, IsDefault: true,
			Variables:    datatypes.JSON([]byte(`["Customer","InvoiceData","OrganizationData"]`)),
			SampleData:   datatypes.JSON([]byte(`{"Customer":{"Name":"Test Customer"},"InvoiceData":{"InvoiceNumber":"INV-2024-001","Total":1000},"OrganizationData":{"Name":"Test Organization"}}`)),
			TemplateType: "pdf",
		},
	}

	for _, t := range seedTemplates {
		var existing templateentities.Template
		if err := db.Where("tenant_id = ? AND template_key = ? AND module = ?", tenantID, t.TemplateKey, t.Module).First(&existing).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return fmt.Errorf("lookup tenant %d template %s: %w", tenantID, t.TemplateKey, err)
			}
			if err := db.Create(&t).Error; err != nil {
				return fmt.Errorf("create tenant %d template %s: %w", tenantID, t.TemplateKey, err)
			}
		}
	}
	standardContracts := []templateentities.TemplateContract{
		{
			TenantID: tenantID, Module: "booking", TemplateKey: "booking_confirmation",
			VariableSchema:    datatypes.JSON([]byte(`{"type":"object","required":["CustomerFirstName","CustomerLastName","ServiceName","BookingReference","TotalAmount","Currency"],"properties":{"CustomerFirstName":{"type":"string"},"CustomerLastName":{"type":"string"},"ServiceName":{"type":"string"},"BookingReference":{"type":"string"},"TotalAmount":{"type":"number"},"Currency":{"type":"string"}}}`)),
			DefaultSampleData: datatypes.JSON([]byte(`{"CustomerFirstName":"Test","CustomerLastName":"Customer","ServiceName":"Test Service","BookingReference":"BK-2024-001","TotalAmount":100,"Currency":"EUR"}`)),
		},
		{
			TenantID: tenantID, Module: "invoice", TemplateKey: "invoice",
			VariableSchema:    datatypes.JSON([]byte(`{"type":"object","required":["Customer","InvoiceData","OrganizationData"],"properties":{"Customer":{"type":"object"},"InvoiceData":{"type":"object"},"OrganizationData":{"type":"object"}}}`)),
			DefaultSampleData: datatypes.JSON([]byte(`{"Customer":{"Name":"Test Customer"},"InvoiceData":{"InvoiceNumber":"INV-2024-001","Total":1000},"OrganizationData":{"Name":"Test Organization"}}`)),
		},
	}
	for _, contract := range standardContracts {
		var existing templateentities.TemplateContract
		err := db.Where("tenant_id = ? AND module = ? AND template_key = ?", tenantID, contract.Module, contract.TemplateKey).First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if err := db.Create(&contract).Error; err != nil {
				return fmt.Errorf("create tenant %d contract %s: %w", tenantID, contract.TemplateKey, err)
			}
		} else if err != nil {
			return fmt.Errorf("lookup tenant %d contract %s: %w", tenantID, contract.TemplateKey, err)
		}
	}
	return nil
}

func strPtr(s string) *string { return &s }

func normalizePreviewData(data map[string]interface{}) map[string]interface{} {
	if data == nil {
		data = map[string]interface{}{}
	}
	defaults := map[string]interface{}{
		"AppName":         "Unburdy",
		"CompanyName":     "Unburdy",
		"CompanyAddress":  "",
		"SupportEmail":    "support@unburdy.de",
		"ClientName":      "Max Mustermann",
		"AppointmentDate": "21.11.2026",
		"TimeFrom":        "10:00",
		"TimeTo":          "11:00",
		"Title":           "Termin",
		"Description":     "",
		"Duration":        60,
		"Location":        "",
		"Type":            "Termin",
	}
	for key, value := range defaults {
		if data[key] == nil {
			data[key] = value
		}
	}

	customData, ok := data["CustomData"].(map[string]interface{})
	if !ok || customData == nil {
		customData = map[string]interface{}{}
		data["CustomData"] = customData
	}
	customDefaults := map[string]interface{}{
		"ClientName":       "Max Mustermann",
		"IsSeries":         false,
		"AppointmentCount": 1,
		"Appointments":     []interface{}{map[string]interface{}{"Date": "21.11.2026", "TimeFrom": "10:00", "TimeTo": "11:00"}},
		"AppointmentDate":  "21.11.2026",
		"TimeFrom":         "10:00",
		"TimeTo":           "11:00",
		"Title":            "Termin",
		"Description":      "",
		"Duration":         60,
		"Location":         "",
		"Type":             "Termin",
	}
	for key, value := range customDefaults {
		if customData[key] == nil {
			customData[key] = value
		}
	}
	organization, ok := data["organization"].(map[string]interface{})
	if !ok || organization == nil {
		organization = map[string]interface{}{}
		data["organization"] = organization
	}
	if organization["bank_account"] == nil {
		organization["bank_account"] = map[string]interface{}{
			"owner": "",
			"bank":  "",
			"iban":  "",
			"bic":   "",
		}
	} else if bankAccount, ok := organization["bank_account"].(map[string]interface{}); ok {
		for _, key := range []string{"owner", "bank", "iban", "bic"} {
			if bankAccount[key] == nil {
				bankAccount[key] = ""
			}
		}
	}

	for _, key := range []string{"client", "cost_provider", "totals"} {
		if _, ok := data[key].(map[string]interface{}); !ok {
			data[key] = map[string]interface{}{}
		}
	}
	if _, ok := data["invoice_items"].([]interface{}); !ok {
		data["invoice_items"] = []interface{}{}
	}
	return data
}

// formatValue returns a string representation for common scalar types.
func formatValue(v interface{}) string {
	switch val := v.(type) {
	case float64:
		return fmt.Sprintf("%.2f", val)
	case float32:
		return fmt.Sprintf("%.2f", val)
	case int:
		return fmt.Sprintf("%d", val)
	case int32:
		return fmt.Sprintf("%d", val)
	case int64:
		return fmt.Sprintf("%d", val)
	case string:
		return val
	default:
		return fmt.Sprintf("%v", val)
	}
}

// lookupPayloadValue resolves a dotted path against the request payload's
// `data` object. It supports nested maps and arrays. For arrays of objects
// it will try to join `Description` fields or stringify elements.
func lookupPayloadValue(payload map[string]interface{}, path string) (string, bool) {
	if payload == nil {
		return "", false
	}
	d, ok := payload["data"].(map[string]interface{})
	if !ok || d == nil {
		return "", false
	}
	segments := strings.Split(path, ".")
	var cur interface{} = d
	for i, seg := range segments {
		last := i == len(segments)-1
		switch c := cur.(type) {
		case map[string]interface{}:
			next, ok := c[seg]
			if !ok {
				return "", false
			}
			if last {
				return formatValue(next), true
			}
			cur = next
		case []interface{}:
			// If this is the last segment, try to render the array
			if last {
				parts := []string{}
				for _, elem := range c {
					if em, ok := elem.(map[string]interface{}); ok {
						if desc, ok := em["Description"].(string); ok {
							parts = append(parts, desc)
							continue
						}
					}
					parts = append(parts, formatValue(elem))
				}
				return strings.Join(parts, ", "), true
			}
			// otherwise try first element as representative
			if len(c) > 0 {
				cur = c[0]
				continue
			}
			return "", false
		default:
			return "", false
		}
	}
	return "", false
}

// renderTemplateString replaces dot-style placeholders in `content` using
// values from `dataMap` and falling back to `payload` dotted-path lookup.
func renderTemplateString(content string, payload map[string]interface{}, dataMap map[string]string) string {
	content = strings.ReplaceAll(content, "\\{\\{", "{{")
	content = strings.ReplaceAll(content, "\\}\\}", "}}")
	re := regexp.MustCompile(`\{\{\s*\.([A-Za-z0-9_.]+)\s*\}\}`)
	rendered := re.ReplaceAllStringFunc(content, func(m string) string {
		parts := re.FindStringSubmatch(m)
		if len(parts) < 2 {
			return ""
		}
		key := parts[1]
		if v, ok := dataMap[key]; ok {
			return v
		}
		if v, ok := lookupPayloadValue(payload, key); ok {
			return v
		}
		return ""
	})
	return rendered
}

func renderGoTemplateString(content string, data interface{}) (string, error) {
	tmpl, err := template.New("template").Option("missingkey=zero").Parse(normalizeLegacyTemplateContent(content))
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func normalizeLegacyTemplateContent(content string) string {
	content = strings.ReplaceAll(content, `\r\n`, "\n")
	content = strings.ReplaceAll(content, `\n`, "\n")
	content = strings.ReplaceAll(content, `\t`, "\t")
	content = strings.ReplaceAll(content, `\\\"`, `"`)
	content = strings.ReplaceAll(content, `\"`, `"`)
	return content
}

// readStorageKey attempts to read a StorageKey path. It tries the provided
// path, and if it isn't readable, also attempts to resolve it relative to common
// locations (repo root, templates directory, etc.). This helps tests that store
// relative paths like `templates/welcome.html`.
func readStorageKey(pathKey string) (string, error) {
	if pathKey == "" {
		return "", fmt.Errorf("empty storage key")
	}

	candidates := []string{
		pathKey,                             // Try as-is first (might be absolute or relative to cwd)
		filepath.Join("templates", pathKey), // Try under templates/ subdirectory
		filepath.Join("startupseed", "email_templates", filepath.Base(pathKey)),
		filepath.Join("..", "backend", "startupseed", "email_templates", filepath.Base(pathKey)),
		filepath.Join("..", "..", "server-test", "templates", filepath.Base(pathKey)),
		filepath.Join("..", "server-test", "templates", filepath.Base(pathKey)),
		filepath.Join("server-test", "templates", filepath.Base(pathKey)),
		filepath.Join("..", "server-test", pathKey), // Try from parent dir
		filepath.Join("..", pathKey),                // Try from parent dir directly
	}

	for _, candidate := range candidates {
		if b, err := os.ReadFile(candidate); err == nil {
			return string(b), nil
		}
	}

	return "", fmt.Errorf("could not read storage key %s (tried %d candidates)", pathKey, len(candidates))
}

// Service providers to expose TemplateService and ContractRegistrar via the
// central service registry so other modules (e.g., client_management) can look them up.
type templateServiceProvider struct{}

func (p *templateServiceProvider) ServiceName() string {
	return "template_service"
}

func (p *templateServiceProvider) ServiceInterface() interface{} {
	return (*services.TemplateService)(nil)
}

func (p *templateServiceProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	svc := services.NewTemplateService(ctx.DB)
	return svc, nil
}

type contractRegistrarProvider struct{}

func (p *contractRegistrarProvider) ServiceName() string {
	return "contract-registrar"
}

func (p *contractRegistrarProvider) ServiceInterface() interface{} {
	return (*services.ContractRegistrar)(nil)
}

func (p *contractRegistrarProvider) Factory(ctx core.ModuleContext) (interface{}, error) {
	r := services.NewContractRegistrar(ctx.DB)
	return r, nil
}

type templatesRouteProvider struct{}

func (r *templatesRouteProvider) GetPrefix() string                { return "" }
func (r *templatesRouteProvider) GetMiddleware() []gin.HandlerFunc { return nil }
func (r *templatesRouteProvider) GetSwaggerTags() []string         { return []string{"templates"} }

func (r *templatesRouteProvider) RegisterRoutes(router *gin.RouterGroup, ctx core.ModuleContext) {
	svc := services.NewTemplateService(ctx.DB)

	// DB-backed templates routes
	templates := router.Group("/templates")

	templates.POST("/render", func(c *gin.Context) {
		var payload map[string]interface{}
		if err := c.ShouldBindJSON(&payload); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("invalid json", "request body invalid"))
			return
		}

		key, _ := payload["template_key"].(string)
		if key == "" {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("template_key required", "template_key missing"))
			return
		}

		channel, _ := payload["channel"].(string)

		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}

		var t templateentities.Template
		q := db.Where("template_key = ?", key).Order("storage_key <> '' DESC").Order("is_default DESC")
		if channel != "" {
			q = q.Where("LOWER(channel) = ?", strings.ToLower(strings.TrimSpace(channel)))
		}
		if err := q.First(&t).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that key"))
			return
		}

		// Validate against simple contract rules where applicable
		if dataMapPayload, ok := payload["data"].(map[string]interface{}); ok {
			valid, errs := validateContractForKey(t.TemplateKey, dataMapPayload)
			if !valid {
				c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("validation failed", strings.Join(errs, "; ")))
				return
			}
		}

		// Try to read template content from storage key if present
		var content string
		if t.StorageKey != "" {
			if s, err := readStorageKey(t.StorageKey); err == nil {
				content = s
			} else {
				log.Printf("templates: read storage key failed: %v", err)
			}
		}

		// Build data map for rendering
		dataMap := map[string]string{}
		if d, ok := payload["data"].(map[string]interface{}); ok {
			for k, v := range d {
				switch val := v.(type) {
				case float32, float64:
					dataMap[k] = fmt.Sprintf("%.2f", val)
				case int, int32, int64:
					dataMap[k] = fmt.Sprintf("%d", val)
				case map[string]interface{}:
					for ik, iv := range val {
						dataMap[k+"."+ik] = fmt.Sprintf("%v", iv)
					}
				default:
					dataMap[k] = fmt.Sprintf("%v", val)
				}
			}
		}

		rendered := ""
		if content != "" {
			rendered = renderTemplateString(content, payload, dataMap)
		}
		if strings.TrimSpace(rendered) == "" {
			// Fallback to service renderer
			if html, err := svc.RenderTemplate(c.Request.Context(), 1, t.ID, payload["data"]); err == nil {
				rendered = html
			}
		}

		// Render subject if available
		var subj string
		if t.Subject != nil {
			subj = renderTemplateString(*t.Subject, payload, dataMap)
		}

		if subj != "" {
			c.JSON(http.StatusOK, models.SuccessResponse("rendered", gin.H{"content": rendered, "subject": subj}))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse("rendered", gin.H{"content": rendered}))
	})

	templates.POST("/preview", func(c *gin.Context) {
		var payload struct {
			Content string                 `json:"content"`
			Data    map[string]interface{} `json:"data"`
		}
		if err := c.ShouldBindJSON(&payload); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("invalid json", "request body invalid"))
			return
		}
		payload.Data = normalizePreviewData(payload.Data)
		if ctx.DB != nil {
			tenantID := templateTenantID(c)
			type organizationLogoRow struct {
				Logo                 []byte `gorm:"column:logo"`
				LogoContentType      string `gorm:"column:logo_content_type"`
				LogoPrint            []byte `gorm:"column:logo_print"`
				LogoPrintContentType string `gorm:"column:logo_print_content_type"`
			}
			var organization organizationLogoRow
			if err := ctx.DB.Table("organizations").
				Select("logo, logo_content_type, logo_print, logo_print_content_type").
				Where("tenant_id = ?", tenantID).
				Order("id ASC").
				Take(&organization).Error; err == nil {
				content := organization.LogoPrint
				contentType := organization.LogoPrintContentType
				if len(content) == 0 {
					content = organization.Logo
					contentType = organization.LogoContentType
				}
				if len(content) > 0 {
					if contentType == "" {
						contentType = "image/png"
					}
					base64Data := base64.StdEncoding.EncodeToString(content)
					payload.Data["logo"] = map[string]interface{}{
						"url":          template.URL("data:" + contentType + ";base64," + base64Data),
						"base64":       base64Data,
						"content_type": contentType,
					}
				}
			}
		}
		if strings.TrimSpace(payload.Content) == "" {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("content required", "content missing"))
			return
		}
		previewContent := normalizeLegacyTemplateContent(payload.Content)
		tmpl, err := template.New("preview").Option("missingkey=zero").Parse(previewContent)
		if err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("template parse error", err.Error()))
			return
		}
		var buf bytes.Buffer
		if err := tmpl.Execute(&buf, payload.Data); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("template render error", err.Error()))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse("rendered", gin.H{"content": buf.String()}))
	})

	templates.GET("", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		tenantID := templateTenantID(c)
		var items []templateentities.Template
		q := db.Model(&templateentities.Template{}).Where("tenant_id = ?", tenantID)
		if ttype := c.Query("template_type"); ttype != "" {
			q = q.Where("LOWER(template_type) = ?", strings.ToLower(ttype))
		}
		if channel := c.Query("channel"); channel != "" {
			q = q.Where("LOWER(channel) = ?", strings.ToLower(strings.TrimSpace(channel)))
		}
		if err := q.Find(&items).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("db error", err.Error()))
			return
		}
		c.JSON(http.StatusOK, models.SuccessListResponse(items, 1, len(items), len(items)))
	})

	templates.POST("", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var payload map[string]interface{}
		if err := c.ShouldBindJSON(&payload); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("invalid json", "request body invalid"))
			return
		}
		tenantID := templateTenantID(c)
		t := templateentities.Template{
			TenantID:     tenantID,
			Module:       "user",
			TemplateType: "email",
			Channel:      templateentities.ChannelEmail,
			Name:         "",
			Description:  "",
			IsActive:     true,
			IsDefault:    false,
		}
		// Normalize template identity consistently for UI-created templates.
		// PDF is the canonical channel; DOCUMENT is accepted as a legacy alias.
		if v, ok := payload["template_type"].(string); ok {
			t.TemplateType = v
		}
		if v, ok := payload["channel"].(string); ok {
			t.Channel = templateentities.Channel(strings.ToUpper(strings.TrimSpace(v)))
		}
		if t.Channel == "DOCUMENT" {
			t.Channel = templateentities.ChannelPDF
		}
		if t.TemplateType == "free_invoice" {
			t.TemplateType = "free_invoice"
			t.Module = "client-management"
			t.Channel = templateentities.ChannelPDF
			if strings.TrimSpace(t.TemplateKey) == "" {
				t.TemplateKey = "free-invoice"
			}
		} else if t.TemplateType == "invoice" {
			t.Module = "client-management"
			t.Channel = templateentities.ChannelPDF
			if strings.TrimSpace(t.TemplateKey) == "" {
				t.TemplateKey = "invoice"
			}
		}
		if strings.TrimSpace(t.TemplateKey) != "" {
			var contract templateentities.TemplateContract
			if err := db.Where("tenant_id = ? AND template_key = ?", templateTenantID(c), t.TemplateKey).First(&contract).Error; err == nil {
				var schema map[string]interface{}
				variableNames := make([]string, 0)
				if json.Unmarshal(contract.VariableSchema, &schema) == nil {
					if properties, ok := schema["properties"].(map[string]interface{}); ok {
						for name := range properties {
							variableNames = append(variableNames, name)
						}
						sort.Strings(variableNames)
					}
				}
				if bs, err := json.Marshal(variableNames); err == nil {
					t.Variables = datatypes.JSON(bs)
				}
				t.SampleData = contract.DefaultSampleData
			}
		}
		if v, ok := payload["template_key"].(string); ok {
			t.TemplateKey = v
		}
		if v, ok := payload["module"].(string); ok && strings.TrimSpace(v) != "" {
			t.Module = strings.TrimSpace(v)
		}
		if v, ok := payload["organization_id"].(float64); ok && v > 0 {
			orgID := uint(v)
			t.OrganizationID = &orgID
		}
		if v, ok := payload["name"].(string); ok {
			t.Name = v
		}
		if v, ok := payload["description"].(string); ok {
			t.Description = v
		}
		if v, ok := payload["is_active"].(bool); ok {
			t.IsActive = v
		}
		if v, ok := payload["is_default"].(bool); ok {
			t.IsDefault = v
		}
		if v, ok := payload["template_type"].(string); ok {
			t.TemplateType = v
		}
		if v, ok := payload["template_key"].(string); ok {
			t.TemplateKey = v
		}
		if v, ok := payload["module"].(string); ok {
			t.Module = v
		}
		if v, ok := payload["organization_id"].(float64); ok && v > 0 {
			orgID := uint(v)
			t.OrganizationID = &orgID
		}
		if v, ok := payload["channel"].(string); ok {
			channel := templateentities.Channel(strings.ToUpper(strings.TrimSpace(v)))
			if channel == "DOCUMENT" {
				channel = templateentities.ChannelPDF
			}
			t.Channel = channel
		}
		if t.TemplateType == "free_invoice" {
			t.Module = "client-management"
			t.Channel = templateentities.ChannelPDF
			if strings.TrimSpace(t.TemplateKey) == "" {
				t.TemplateKey = "free-invoice"
			}
		} else if t.TemplateType == "invoice" {
			t.Module = "client-management"
			t.Channel = templateentities.ChannelPDF
			if strings.TrimSpace(t.TemplateKey) == "" {
				t.TemplateKey = "invoice"
			}
		}
		if v, ok := payload["subject"].(string); ok {
			t.Subject = &v
		}
		if v, ok := payload["variables"]; ok {
			if bs, err := json.Marshal(v); err == nil {
				t.Variables = datatypes.JSON(bs)
			}
		}
		if v, ok := payload["sample_data"]; ok {
			if bs, err := json.Marshal(v); err == nil {
				t.SampleData = datatypes.JSON(bs)
			}
		}
		if t.OrganizationID == nil {
			var organization struct{ ID uint }
			if err := db.Table("organizations").Select("id").
				Where("tenant_id = ?", tenantID).Order("id ASC").Take(&organization).Error; err == nil && organization.ID > 0 {
				orgID := organization.ID
				t.OrganizationID = &orgID
			}
		}
		if strings.TrimSpace(t.TemplateKey) == "" {
			key := strings.ToLower(strings.TrimSpace(t.Name))
			replacer := strings.NewReplacer(" ", "-", "_", "-", "ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss")
			t.TemplateKey = replacer.Replace(key)
		}
		if contractTemplateKey := t.TemplateKey; contractTemplateKey != "" {
			var contract templateentities.TemplateContract
			if err := db.Where("tenant_id = ? AND template_key = ?", tenantID, contractTemplateKey).First(&contract).Error; err == nil {
				var schema map[string]interface{}
				variableNames := make([]string, 0)
				if json.Unmarshal(contract.VariableSchema, &schema) == nil {
					if properties, ok := schema["properties"].(map[string]interface{}); ok {
						for name := range properties {
							variableNames = append(variableNames, name)
						}
						sort.Strings(variableNames)
					}
				}
				if bs, err := json.Marshal(variableNames); err == nil {
					t.Variables = datatypes.JSON(bs)
				}
				t.SampleData = contract.DefaultSampleData
			}
		}
		// If content provided, persist to server-test/templates and set StorageKey
		if v, ok := payload["content"].(string); ok && v != "" {
			dir := "server-test/templates"
			_ = os.MkdirAll(dir, 0o755)
			fname := fmt.Sprintf("%s/template_%d.html", dir, time.Now().UnixNano())
			if err := os.WriteFile(fname, []byte(v), 0o644); err == nil {
				t.StorageKey = fname
			}
		}

		if err := db.Create(&t).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("db error", err.Error()))
			return
		}
		c.JSON(http.StatusCreated, models.SuccessResponse("created", t))
	})

	templates.GET("/default", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		ttype := c.Query("template_type")
		channel := c.Query("channel")
		var t templateentities.Template
		q := db.Where("tenant_id = ? AND is_default = ?", templateTenantID(c), true)
		if ttype != "" {
			q = q.Where("template_type = ?", ttype)
		}
		if channel != "" {
			q = q.Where("channel = ?", channel)
		}
		if err := q.First(&t).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that id"))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse("retrieved", t))
	})

	templates.GET("/:id", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var id uint
		fmt.Sscanf(c.Param("id"), "%d", &id)
		var t templateentities.Template
		if err := db.Where("id = ? AND tenant_id = ?", id, templateTenantID(c)).First(&t).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that id"))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse("retrieved", t))
	})

	templates.GET("/:id/content", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var id uint
		fmt.Sscanf(c.Param("id"), "%d", &id)
		var t templateentities.Template
		if err := db.Where("id = ? AND tenant_id = ?", id, templateTenantID(c)).First(&t).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that id"))
			return
		}
		content := ""
		if t.StorageKey != "" {
			if b, err := readStorageKey(t.StorageKey); err == nil {
				content = b
			}
		}
		tCopy := t
		tCopy.SampleData = t.SampleData
		c.JSON(http.StatusOK, models.SuccessResponse("template content", gin.H{
			"template": tCopy,
			"content":  content,
		}))
	})

	templates.PUT("/:id", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var id uint
		fmt.Sscanf(c.Param("id"), "%d", &id)
		var payload map[string]interface{}
		if err := c.ShouldBindJSON(&payload); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("invalid json", "request body invalid"))
			return
		}
		var t templateentities.Template
		if err := db.Where("id = ? AND tenant_id = ?", id, templateTenantID(c)).First(&t).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that id"))
			return
		}
		if v, ok := payload["name"].(string); ok {
			t.Name = v
		}
		if v, ok := payload["description"].(string); ok {
			t.Description = v
		}
		if v, ok := payload["is_active"].(bool); ok {
			t.IsActive = v
		}
		if v, ok := payload["is_default"].(bool); ok {
			t.IsDefault = v
		}
		if v, ok := payload["variables"]; ok {
			if bs, err := json.Marshal(v); err == nil {
				t.Variables = datatypes.JSON(bs)
			}
		}
		if v, ok := payload["sample_data"]; ok {
			if bs, err := json.Marshal(v); err == nil {
				t.SampleData = datatypes.JSON(bs)
			}
		}
		if v, ok := payload["content"].(string); ok {
			if strings.TrimSpace(v) != "" {
				dir := "server-test/templates"
				_ = os.MkdirAll(dir, 0o755)
				fname := fmt.Sprintf("%s/template_%d.html", dir, time.Now().UnixNano())
				if err := os.WriteFile(fname, []byte(v), 0o644); err == nil {
					t.StorageKey = fname
				}
			}
		}
		if err := db.Save(&t).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("db error", err.Error()))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse("updated", t))
	})

	templates.POST("/:id/render", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var id uint
		fmt.Sscanf(c.Param("id"), "%d", &id)
		var payload map[string]interface{}
		_ = c.ShouldBindJSON(&payload)
		var t templateentities.Template
		if err := db.First(&t, id).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that id"))
			return
		}
		var content string
		if t.StorageKey != "" {
			if b, err := readStorageKey(t.StorageKey); err == nil {
				content = b
			}
		}
		dataMap := map[string]string{}
		if d, ok := payload["data"].(map[string]interface{}); ok {
			for k, v := range d {
				dataMap[k] = fmt.Sprintf("%v", v)
			}
		}
		if content != "" {
			renderData := payload
			if data, ok := payload["data"].(map[string]interface{}); ok {
				renderData = data
			}
			rendered, err := renderGoTemplateString(content, renderData)
			if err != nil {
				c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("template render error", err.Error()))
				return
			}
			if t.Subject != nil {
				subj, err := renderGoTemplateString(*t.Subject, renderData)
				if err != nil {
					c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("subject render error", err.Error()))
					return
				}
				c.JSON(http.StatusOK, models.SuccessResponse("rendered", gin.H{"content": rendered, "subject": subj}))
				return
			}
			c.JSON(http.StatusOK, models.SuccessResponse("rendered", gin.H{"content": rendered}))
			return
		}
		// Fallback
		if html, err := svc.RenderTemplate(c.Request.Context(), templateTenantID(c), id, payload["data"]); err == nil {
			c.JSON(http.StatusOK, models.SuccessResponse("rendered", gin.H{"content": html}))
			return
		}
		c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("render error", "could not render template"))
	})

	templates.DELETE("/:id", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var id uint
		fmt.Sscanf(c.Param("id"), "%d", &id)
		if err := db.Delete(&templateentities.Template{}, id).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("db error", err.Error()))
			return
		}
		c.JSON(http.StatusNoContent, models.SuccessMessageResponse("deleted"))
	})

	templates.POST("/:id/duplicate", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var id uint
		fmt.Sscanf(c.Param("id"), "%d", &id)
		var payload map[string]interface{}
		_ = c.ShouldBindJSON(&payload)
		var src templateentities.Template
		if err := db.First(&src, id).Error; err != nil {
			c.JSON(http.StatusNotFound, models.ErrorResponseFunc("template not found", "no template with that id"))
			return
		}
		copyRec := src
		copyRec.ID = 0
		copyRec.TenantID = templateTenantID(c)
		if name, ok := payload["name"].(string); ok {
			copyRec.Name = name
		}
		if key, ok := payload["template_key"].(string); ok {
			copyRec.TemplateKey = key
		}
		if err := db.Create(&copyRec).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("db error", err.Error()))
			return
		}
		c.JSON(http.StatusCreated, models.SuccessResponse("created", copyRec))
	})

	// Contracts and helper endpoints used by tests (DB-backed)
	templates.GET("/contracts", func(c *gin.Context) {
		db := ctx.DB
		if db == nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("no db", "database not available"))
			return
		}
		var contracts []templateentities.TemplateContract
		if err := db.Where("tenant_id = ?", templateTenantID(c)).Find(&contracts).Error; err != nil {
			c.JSON(http.StatusInternalServerError, models.ErrorResponseFunc("db error", err.Error()))
			return
		}
		c.JSON(http.StatusOK, models.SuccessResponse("contracts", contracts))
	})

	templates.GET("/contracts/by-key/:key", func(c *gin.Context) {
		key := c.Param("key")
		writeContractByKey(c, key, ctx.DB)
	})

	templates.GET("/contracts/:key", func(c *gin.Context) {
		key := c.Param("key")
		writeContractByKey(c, key, ctx.DB)
	})

	templates.GET("/contracts/:key/sample-data", func(c *gin.Context) {
		key := c.Param("key")
		db := ctx.DB
		if db != nil {
			var contract templateentities.TemplateContract
			if err := db.Where("tenant_id = ? AND template_key = ?", templateTenantID(c), key).First(&contract).Error; err == nil {
				var m map[string]interface{}
				_ = json.Unmarshal([]byte(contract.DefaultSampleData), &m)
				c.JSON(http.StatusOK, models.SuccessResponse("sample data", m))
				return
			}
		}
		// Fallbacks
		switch key {
		case "welcome":
			c.JSON(http.StatusOK, models.SuccessResponse("sample data", gin.H{"FirstName": "John", "LastName": "Doe"}))
		default:
			c.JSON(http.StatusOK, models.SuccessResponse("sample data", gin.H{}))
		}
	})

	templates.POST("/contracts/:key/validate", func(c *gin.Context) {
		key := c.Param("key")
		var payload map[string]interface{}
		if err := c.ShouldBindJSON(&payload); err != nil {
			c.JSON(http.StatusBadRequest, models.ErrorResponseFunc("invalid json", err.Error()))
			return
		}
		var contract templateentities.TemplateContract
		valid, errs := true, []string{}
		if ctx.DB != nil {
			if err := ctx.DB.Where("tenant_id = ? AND template_key = ?", templateTenantID(c), key).First(&contract).Error; err == nil {
				if key == "welcome" {
					valid, errs = validateContractForKey(key, payload)
				} else {
					valid, errs = validateContractJSON(contract.VariableSchema, payload)
				}
			} else {
				valid, errs = validateContractForKey(key, payload)
			}
		}
		c.JSON(http.StatusOK, models.SuccessResponse("validated", gin.H{"valid": valid, "errors": errs}))
	})
}

func templateTenantID(c *gin.Context) uint {
	if tenantID, err := baseAPI.GetTenantID(c); err == nil {
		return tenantID
	}
	if tenantID, exists := c.Get("tenant_id"); exists {
		switch value := tenantID.(type) {
		case uint:
			return value
		case float64:
			return uint(value)
		case int:
			return uint(value)
		}
	}
	return 1
}

func writeContractByKey(c *gin.Context, key string, db *gorm.DB) {
	if db != nil {
		var contract templateentities.TemplateContract
		if err := db.Where("tenant_id = ? AND template_key = ?", templateTenantID(c), key).First(&contract).Error; err == nil {
			c.JSON(http.StatusOK, models.SuccessResponse("contract", gin.H{
				"template_key":        contract.TemplateKey,
				"variable_schema":     json.RawMessage(contract.VariableSchema),
				"default_sample_data": json.RawMessage(contract.DefaultSampleData),
			}))
			return
		}
	}
	switch key {
	case "welcome":
		c.JSON(http.StatusOK, models.SuccessResponse("contract", gin.H{
			"template_key": "welcome",
			"variable_schema": gin.H{
				"type":     "object",
				"required": []string{"FirstName", "LastName", "OrganizationName"},
				"properties": gin.H{
					"FirstName":        gin.H{"type": "string"},
					"LastName":         gin.H{"type": "string"},
					"OrganizationName": gin.H{"type": "string"},
					"ActivationLink":   gin.H{"type": "string"},
				},
			},
		}))
	case "booking_confirmation":
		c.JSON(http.StatusOK, models.SuccessResponse("contract", gin.H{"template_key": "booking_confirmation", "variable_schema": gin.H{"type": "object", "properties": gin.H{"Booking": gin.H{}}}}))
	case "password_reset":
		c.JSON(http.StatusOK, models.SuccessResponse("contract", gin.H{"template_key": "password_reset", "variable_schema": gin.H{"type": "object"}}))
	case "invoice":
		schema := gin.H{
			"type":     "object",
			"required": []string{"invoice_number", "invoice_date", "organization", "client", "cost_provider", "invoice_items", "totals"},
			"properties": gin.H{
				"invoice_number": gin.H{"type": "string"},
				"invoice_date":   gin.H{"type": "string"},
				"organization":   gin.H{"type": "object"},
				"client":         gin.H{"type": "object"},
				"cost_provider":  gin.H{"type": "object"},
				"invoice_items":  gin.H{"type": "array"},
				"totals":         gin.H{"type": "object"},
			},
		}
		c.JSON(http.StatusOK, models.SuccessResponse("contract", gin.H{
			"template_key":    "invoice",
			"variable_schema": schema,
			"default_sample_data": gin.H{
				"invoice_number": "INV-2026-001",
				"invoice_date":   "21.11.2026",
				"organization":   gin.H{"name": "Praxis Mustermann", "street_address": "Therapieweg 5"},
				"client":         gin.H{"first_name": "Max", "last_name": "Mustermann"},
				"cost_provider":  gin.H{"organization": "Jugendamt Musterstadt"},
				"invoice_items":  []interface{}{gin.H{"description": "Therapiesitzung", "number_units": 1, "total_amount": 150}},
				"totals":         gin.H{"net_total": 150, "tax_amount": 28.5, "gross_total": 178.5},
			},
		}))
	case "free-invoice":
		c.JSON(http.StatusOK, models.SuccessResponse("contract", gin.H{
			"template_key": "free-invoice",
			"variable_schema": gin.H{
				"type":     "object",
				"required": []string{"invoice_number", "invoice_date", "subject", "organization", "customer", "invoice_items", "totals"},
				"properties": gin.H{
					"invoice_number":    gin.H{"type": "string"},
					"invoice_date":      gin.H{"type": "string"},
					"subject":           gin.H{"type": "string"},
					"your_reference":    gin.H{"type": "string"},
					"introduction_text": gin.H{"type": "string"},
					"organization":      gin.H{"type": "object"},
					"customer":          gin.H{"type": "object"},
					"invoice_items":     gin.H{"type": "array"},
					"totals":            gin.H{"type": "object"},
				},
			},
			"default_sample_data": gin.H{
				"invoice_number":    "INV-2026-001",
				"invoice_date":      "21.11.2026",
				"subject":           "Kostenübernahme",
				"your_reference":    "AZ-2026-001",
				"introduction_text": "Für die folgenden Leistungen berechnen wir:",
				"organization":      gin.H{"name": "Praxis Mustermann", "street_address": "Therapieweg 5"},
				"customer":          gin.H{"name": "Schule Musterstadt", "address": "Schulweg 1"},
				"invoice_items":     []interface{}{gin.H{"description": "Gruppenangebot", "number_units": 1.5, "unit_price": 150, "total_amount": 225}},
				"totals":            gin.H{"net_total": 225, "tax_amount": 0, "gross_total": 225},
			},
		}))
	default:
		c.JSON(http.StatusNotFound, models.ErrorResponseFunc("contract not found", "no contract with that key"))
	}
}

// validateContractForKey performs simple, test-focused validation for known
// template keys. Returns (valid, errors).
func validateContractJSON(schema datatypes.JSON, payload map[string]interface{}) (bool, []string) {
	var parsed map[string]interface{}
	if err := json.Unmarshal(schema, &parsed); err != nil {
		return true, nil
	}
	errors := validateJSONSchemaValue(parsed, payload, "")
	return len(errors) == 0, errors
}

func validateJSONSchemaValue(schema map[string]interface{}, value interface{}, path string) []string {
	errors := []string{}
	if required, ok := schema["required"].([]interface{}); ok {
		obj, isObject := value.(map[string]interface{})
		if isObject {
			for _, field := range required {
				name, _ := field.(string)
				if name == "" {
					continue
				}
				fieldPath := name
				if path != "" {
					fieldPath = path + "." + name
				}
				if _, exists := obj[name]; !exists {
					errors = append(errors, fieldPath+" is required")
				}
			}
		}
	}
	if requiredStrings, ok := schema["required"].([]string); ok {
		obj, isObject := value.(map[string]interface{})
		if isObject {
			for _, name := range requiredStrings {
				fieldPath := name
				if path != "" {
					fieldPath = path + "." + name
				}
				if _, exists := obj[name]; !exists {
					errors = append(errors, fieldPath+" is required")
				}
			}
		}
	}

	expectedType, _ := schema["type"].(string)
	switch expectedType {
	case "object":
		obj, ok := value.(map[string]interface{})
		if !ok {
			errors = append(errors, pathLabel(path)+" must be an object")
			return errors
		}
		if properties, ok := schema["properties"].(map[string]interface{}); ok {
			for name, rawProperty := range properties {
				child, exists := obj[name]
				if !exists {
					continue
				}
				if propertySchema, ok := rawProperty.(map[string]interface{}); ok {
					childPath := name
					if path != "" {
						childPath = path + "." + name
					}
					errors = append(errors, validateJSONSchemaValue(propertySchema, child, childPath)...)
				}
			}
		}
	case "array":
		if _, ok := value.([]interface{}); !ok {
			errors = append(errors, pathLabel(path)+" must be an array")
		}
	case "string":
		if _, ok := value.(string); !ok {
			errors = append(errors, pathLabel(path)+" must be a string")
		}
	case "number", "integer":
		switch value.(type) {
		case float64, float32, int, int32, int64, json.Number:
		default:
			errors = append(errors, pathLabel(path)+" must be a number")
		}
	}
	return errors
}

func pathLabel(path string) string {
	if path == "" {
		return "value"
	}
	return path
}

func validateContractForKey(key string, payload map[string]interface{}) (bool, []string) {
	log.Printf("templates: validateContractForKey key=%s payload_keys=%v", key, func() []string {
		ks := []string{}
		for k := range payload {
			ks = append(ks, k)
		}
		return ks
	}())
	switch key {
	case "welcome":
		errs := []string{}
		if _, ok := payload["FirstName"]; !ok {
			errs = append(errs, "FirstName is required")
		}
		if _, ok := payload["LastName"]; !ok {
			errs = append(errs, "LastName is required")
		}
		return len(errs) == 0, errs
	case "invoice":
		// Invoice validation is lenient in this test harness
		return true, nil
	default:
		return true, nil
	}
}
