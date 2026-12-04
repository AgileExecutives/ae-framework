package templates

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	templateentities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestTemplateRoutesExposeSeededDefaultAndContractAlias(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	mod := NewTemplatesModule()

	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	ctx := core.ModuleContext{DB: db}

	if err := mod.Initialize(ctx); err != nil {
		t.Fatalf("initialize templates module: %v", err)
	}

	// Seed default templates for tenant 1
	if err := registerTemplatesForTenant(ctx, 1); err != nil {
		t.Fatalf("register templates for tenant: %v", err)
	}

	// Register contracts for testing
	registrar := services.NewContractRegistrar(db)
	welcomeJSON := []byte(`{"type":"object","properties":{"User":{"type":"object"}},"template_key":"welcome"}`)
	if err := registrar.RegisterContractFromBytes(1, "user", "welcome-contract.json", welcomeJSON); err != nil {
		t.Fatalf("register welcome contract: %v", err)
	}

	for _, routeProvider := range mod.Routes() {
		routeProvider.RegisterRoutes(router.Group("/api/v1"), ctx)
	}

	assertOK(t, router, "/api/v1/templates/default?template_type=email&channel=EMAIL")
	assertOK(t, router, "/api/v1/templates/contracts/by-key/welcome")
}

func TestTemplateModuleSeedsDatabaseDefaults(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}

	mod := NewTemplatesModule()
	ctx := core.ModuleContext{DB: db}
	if err := mod.Initialize(ctx); err != nil {
		t.Fatalf("initialize templates module with db: %v", err)
	}

	// Module now performs per-tenant seeding via RegisterContracts callbacks.
	// Call the helper to seed tenant-scoped templates for tenant ID 1.
	if err := registerTemplatesForTenant(ctx, 1); err != nil {
		t.Fatalf("register templates for tenant: %v", err)
	}

	// Ensure there are template_contracts for the tenant. In the full
	// application these are created by module RegisterContracts implementations
	// or by scanning shared/modules; in this unit test register minimal
	// contract JSONs directly using the ContractRegistrar helper.
	registrar := services.NewContractRegistrar(db)
	welcomeJSON := []byte(`{"type":"object","properties":{"User":{"type":"object"}},"template_key":"welcome"}`)
	if err := registrar.RegisterContractFromBytes(1, "user", "welcome-contract.json", welcomeJSON); err != nil {
		t.Fatalf("register welcome contract: %v", err)
	}
	passwordResetJSON := []byte(`{"type":"object","properties":{"Reset":{"type":"object"}},"template_key":"password_reset"}`)
	if err := registrar.RegisterContractFromBytes(1, "user", "password_reset-contract.json", passwordResetJSON); err != nil {
		t.Fatalf("register password_reset contract: %v", err)
	}

	var templateCount int64
	if err := db.Model(&templateentities.Template{}).Count(&templateCount).Error; err != nil {
		t.Fatalf("count templates: %v", err)
	}
	if templateCount == 0 {
		t.Fatal("expected default templates to be seeded")
	}

	var contractCount int64
	if err := db.Model(&templateentities.TemplateContract{}).Count(&contractCount).Error; err != nil {
		t.Fatalf("count template contracts: %v", err)
	}
	if contractCount == 0 {
		t.Fatal("expected default template contracts to be seeded")
	}

	var welcome templateentities.Template
	if err := db.Where("template_key = ?", "welcome").First(&welcome).Error; err != nil {
		t.Fatalf("load welcome template: %v", err)
	}
	if welcome.Name == "" {
		t.Fatal("welcome template record was not seeded")
	}
}

func TestWelcomeContractValidation(t *testing.T) {
	schema := datatypes.JSON([]byte(`{"type":"object","required":["FirstName","LastName","OrganizationName"],"properties":{"FirstName":{"type":"string"},"LastName":{"type":"string"},"OrganizationName":{"type":"string"},"ActivationLink":{"type":"string"}}}`))

	valid, errors := validateContractJSON(schema, map[string]interface{}{
		"FirstName":        "John",
		"LastName":         "Doe",
		"OrganizationName": "Test Company",
	})
	if !valid || len(errors) != 0 {
		t.Fatalf("valid welcome contract should pass: valid=%v errors=%v", valid, errors)
	}

	valid, errors = validateContractJSON(schema, map[string]interface{}{
		"FirstName": "John",
	})
	if valid || len(errors) == 0 {
		t.Fatalf("invalid welcome contract should fail: valid=%v errors=%v", valid, errors)
	}
}

func TestInvoiceContractValidation(t *testing.T) {
	schema := datatypes.JSON([]byte(`{"type":"object","required":["invoice_number","organization","invoice_items","totals"],"properties":{"invoice_number":{"type":"string"},"organization":{"type":"object"},"invoice_items":{"type":"array"},"totals":{"type":"object"}}}`))

	valid, errors := validateContractJSON(schema, map[string]interface{}{
		"invoice_number": "INV-1",
		"organization":   map[string]interface{}{"name": "Praxis"},
		"invoice_items":  []interface{}{map[string]interface{}{"description": "Session"}},
		"totals":         map[string]interface{}{"gross_total": 178.5},
	})
	if !valid || len(errors) != 0 {
		t.Fatalf("valid invoice should pass: valid=%v errors=%v", valid, errors)
	}

	valid, errors = validateContractJSON(schema, map[string]interface{}{
		"invoice_number": 42,
		"organization":   "invalid",
	})
	if valid || len(errors) == 0 {
		t.Fatalf("invalid invoice should fail: valid=%v errors=%v", valid, errors)
	}
}

func TestTemplateContentUpdateRoundTrip(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	mod := NewTemplatesModule()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	ctx := core.ModuleContext{DB: db}
	if err := mod.Initialize(ctx); err != nil {
		t.Fatalf("initialize templates module: %v", err)
	}
	for _, routeProvider := range mod.Routes() {
		routeProvider.RegisterRoutes(router.Group("/api/v1"), ctx)
	}

	createBody := bytes.NewBufferString(`{"name":"Invoice Mail","template_type":"email","channel":"EMAIL","template_key":"invoice_mail","content":"Hello {{.name}}","is_active":true,"is_default":false}`)
	createRequest := httptest.NewRequest(http.MethodPost, "/api/v1/templates", createBody)
	createRequest.Header.Set("Content-Type", "application/json")
	createRecorder := httptest.NewRecorder()
	router.ServeHTTP(createRecorder, createRequest)
	if createRecorder.Code != http.StatusCreated {
		t.Fatalf("create returned %d: %s", createRecorder.Code, createRecorder.Body.String())
	}

	var created templateentities.Template
	if err := db.Where("template_key = ?", "invoice_mail").First(&created).Error; err != nil {
		t.Fatalf("load created template: %v", err)
	}

	updateBody := bytes.NewBufferString(`{"name":"Invoice Mail Updated","content":"Updated <strong>{{.name}}</strong>","is_active":true,"is_default":true}`)
	updateRequest := httptest.NewRequest(http.MethodPut, "/api/v1/templates/"+fmt.Sprintf("%d", created.ID), updateBody)
	updateRequest.Header.Set("Content-Type", "application/json")
	updateRecorder := httptest.NewRecorder()
	router.ServeHTTP(updateRecorder, updateRequest)
	if updateRecorder.Code != http.StatusOK {
		t.Fatalf("update returned %d: %s", updateRecorder.Code, updateRecorder.Body.String())
	}

	contentRequest := httptest.NewRequest(http.MethodGet, "/api/v1/templates/"+fmt.Sprintf("%d", created.ID)+"/content", nil)
	contentRecorder := httptest.NewRecorder()
	router.ServeHTTP(contentRecorder, contentRequest)
	if contentRecorder.Code != http.StatusOK {
		t.Fatalf("content returned %d: %s", contentRecorder.Code, contentRecorder.Body.String())
	}
	if !bytes.Contains(contentRecorder.Body.Bytes(), []byte("Updated")) {
		t.Fatalf("updated content not returned: %s", contentRecorder.Body.String())
	}
}

func TestTemplatePreviewNormalizesNestedBankAccount(t *testing.T) {
	data := normalizePreviewData(map[string]interface{}{
		"organization": map[string]interface{}{"name": "Praxis"},
	})
	rendered, err := renderGoTemplateString(
		`{{.organization.name}} {{if .organization.bank_account}}{{.organization.bank_account.bank}}{{end}}`,
		data,
	)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if rendered != "Praxis " {
		t.Fatalf("unexpected normalized preview: %q", rendered)
	}
}

func TestNormalizePreviewDataIncludesBookingCustomData(t *testing.T) {
	data := normalizePreviewData(map[string]interface{}{})
	customData, ok := data["CustomData"].(map[string]interface{})
	if !ok {
		t.Fatal("CustomData missing")
	}
	if customData["ClientName"] != "Max Mustermann" {
		t.Fatalf("unexpected client name: %v", customData["ClientName"])
	}
	if customData["AppointmentDate"] != "21.11.2026" {
		t.Fatalf("unexpected appointment date: %v", customData["AppointmentDate"])
	}
}

func TestTemplatePreviewRendersLogoDataURL(t *testing.T) {
	rendered, err := renderGoTemplateString(
		`<img src="{{.logo.url}}">`,
		map[string]interface{}{
			"logo": map[string]interface{}{
				"url": template.URL("data:image/png;base64,cHJpbnQtbG9nbw=="),
			},
		},
	)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !strings.Contains(rendered, "data:image/png;base64") {
		t.Fatalf("logo data URL missing: %s", rendered)
	}
	if strings.Contains(rendered, "#ZgotmplZ") {
		t.Fatalf("logo data URL was sanitized: %s", rendered)
	}
}

func TestTemplatePreviewRendersGoConditionals(t *testing.T) {
	rendered, err := renderGoTemplateString(
		`Hello {{.name}}{{if .last_name}} {{.last_name}}{{end}}`,
		map[string]interface{}{"name": "Mia", "last_name": "Muster"},
	)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if rendered != "Hello Mia Muster" {
		t.Fatalf("unexpected rendered content: %s", rendered)
	}

	rendered, err = renderGoTemplateString(
		`Hello {{.name}}{{if .last_name}} {{.last_name}}{{end}}`,
		map[string]interface{}{"name": "Mia"},
	)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if rendered != "Hello Mia" {
		t.Fatalf("unexpected rendered content without optional value: %s", rendered)
	}
}

func TestTemplatePreviewRendersUnsavedContent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	mod := NewTemplatesModule()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	ctx := core.ModuleContext{DB: db}
	if err := mod.Initialize(ctx); err != nil {
		t.Fatalf("initialize templates module: %v", err)
	}
	for _, routeProvider := range mod.Routes() {
		routeProvider.RegisterRoutes(router.Group("/api/v1"), ctx)
	}

	body := bytes.NewBufferString(`{"content":"Hello {{.name}}","data":{"name":"Mia"}}`)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/templates/preview", body)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("preview returned %d: %s", recorder.Code, recorder.Body.String())
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("Hello Mia")) {
		t.Fatalf("preview did not render unsaved content: %s", recorder.Body.String())
	}
}

func TestTemplatePreviewNormalizesLegacyEscapedHTML(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	mod := NewTemplatesModule()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite db: %v", err)
	}
	ctx := core.ModuleContext{DB: db}
	if err := mod.Initialize(ctx); err != nil {
		t.Fatalf("initialize templates module: %v", err)
	}
	for _, routeProvider := range mod.Routes() {
		routeProvider.RegisterRoutes(router.Group("/api/v1"), ctx)
	}

	body := bytes.NewBufferString(`{"content":"<div class=\\\"address-section\\\">\\n<h1>{{.subject}}</h1>\\n</div>","data":{"subject":"Kostenübernahme"}}`)
	request := httptest.NewRequest(http.MethodPost, "/api/v1/templates/preview", body)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("preview returned %d: %s", recorder.Code, recorder.Body.String())
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("Kostenübernahme")) {
		t.Fatalf("preview did not render normalized content: %s", recorder.Body.String())
	}
}

func assertOK(t *testing.T, handler http.Handler, path string) {
	t.Helper()
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, path, nil)
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("GET %s returned %d: %s", path, recorder.Code, recorder.Body.String())
	}
}
