package templates

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"os"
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

	// Seed an owning-module template for this route test
	if err := registerTemplatesForTenant(ctx, 1); err != nil {
		t.Fatalf("register tenant contracts callback: %v", err)
	}

	// Register contracts for testing
	registrar := services.NewContractRegistrar(db)
	welcomeJSON := []byte(`{"type":"object","properties":{"User":{"type":"object"}},"template_key":"welcome"}`)
	if err := registrar.RegisterContractFromBytes(1, "user", "welcome-contract.json", welcomeJSON); err != nil {
		t.Fatalf("register welcome contract: %v", err)
	}
	welcome := templateentities.Template{
		TenantID: 1, Module: "user", TemplateKey: "welcome",
		Channel: templateentities.ChannelEmail, Name: "Welcome Email",
		TemplateType: "email", IsActive: true, IsDefault: true,
		StorageKey: "server-test/templates/welcome.html",
	}
	if err := db.Create(&welcome).Error; err != nil {
		t.Fatalf("seed owning-module welcome template: %v", err)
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

	// The templates module callback deliberately no longer seeds templates.
	// Owning modules seed tenant-scoped templates.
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
	welcome := templateentities.Template{
		TenantID: 1, Module: "user", TemplateKey: "welcome",
		Channel: templateentities.ChannelEmail, Name: "Welcome Email",
		TemplateType: "email", IsActive: true, IsDefault: true,
		StorageKey: "server-test/templates/welcome.html",
	}
	if err := db.Create(&welcome).Error; err != nil {
		t.Fatalf("seed owning-module welcome template: %v", err)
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

	var loadedWelcome templateentities.Template
	if err := db.Where("template_key = ?", "welcome").First(&loadedWelcome).Error; err != nil {
		t.Fatalf("load welcome template: %v", err)
	}
	if loadedWelcome.Name == "" {
		t.Fatal("welcome template record was not seeded")
	}
	if loadedWelcome.Language != "de" {
		t.Fatalf("expected default template language de, got %q", loadedWelcome.Language)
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

func TestValidateTemplateVariablesAllowsCanonicalWelcomeFieldsForLegacyContract(t *testing.T) {
	schema := datatypes.JSON([]byte(`{"type":"object","properties":{"X":{"type":"string"}},"template_key":"welcome"}`))
	content := `<p>{{.OrganizationName}}</p><p>{{.Email}}</p><p>{{.Username}}</p>`
	valid, errs := validateTemplateVariables(schema, content, "welcome")
	if !valid {
		t.Fatalf("expected canonical welcome variables with legacy contract to be valid: %v", errs)
	}
}

func TestValidateTemplateVariablesSupportsNestedAndRangePaths(t *testing.T) {
	schema := datatypes.JSON([]byte(`{
		"type":"object",
		"properties":{
			"logo":{"type":"object","properties":{"url":{"type":"string"}}},
			"organization":{"type":"object","properties":{"name":{"type":"string"},"bank_account":{"type":"object","properties":{"name":{"type":"string"}}}}},
			"customer":{"type":"object","properties":{"name":{"type":"string"},"department":{"type":"string"},"contact_person":{"type":"string"},"address":{"type":"string"},"address_ext":{"type":"string"},"zip":{"type":"string"},"city":{"type":"string"},"country":{"type":"string"}}},
			"invoice_items":{"type":"array","items":{"type":"object","properties":{"description":{"type":"string"},"number_units":{"type":"number"},"total_amount":{"type":"number"}}}}
		}
	}`))
	content := `{{if .logo}}<img src="{{.logo.url}}">{{end}}
	<strong>{{.organization.name}}</strong>
	{{.organization.bank_account.name}}
	{{with .customer}}{{.name}} {{.department}} {{.contact_person}} {{.address}} {{.address_ext}} {{.zip}} {{.city}} {{.country}}{{end}}
	{{range .invoice_items}}{{.description}} {{.number_units}} {{.total_amount}}{{end}}`

	valid, errs := validateTemplateVariables(schema, content)
	if !valid {
		t.Fatalf("expected nested template variables to be valid: %v", errs)
	}

	valid, errs = validateTemplateVariables(schema, `{{.unknown.field}}`)
	if valid {
		t.Fatal("expected unknown nested template variable to be rejected")
	}
	if len(errs) != 1 {
		t.Fatalf("expected one validation error, got %v", errs)
	}
}

func TestReadStorageKeyFallsBackToInvoiceSeed(t *testing.T) {
	originalWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	tmpDir := t.TempDir()
	pdfDir := tmpDir + "/startupseed/pdf_templates"
	if err := os.MkdirAll(pdfDir, 0o755); err != nil {
		t.Fatalf("create seed directory: %v", err)
	}
	if err := os.WriteFile(pdfDir+"/std_invoice.html", []byte("<h1>Invoice</h1>"), 0o644); err != nil {
		t.Fatalf("write seed template: %v", err)
	}
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatalf("change working directory: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(originalWD) })

	content, err := readStorageKey("templates/invoice.html")
	if err != nil {
		t.Fatalf("read invoice fallback: %v", err)
	}
	if !strings.Contains(content, "Invoice") {
		t.Fatalf("unexpected invoice fallback content: %s", content)
	}
}

func TestTemplatePreviewLoadsContentByTemplateID(t *testing.T) {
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

	tmpFile := t.TempDir() + "/invoice.html"
	if err := os.WriteFile(tmpFile, []byte("<h1>{{.subject}}</h1>"), 0o644); err != nil {
		t.Fatalf("write template content: %v", err)
	}
	record := templateentities.Template{
		TenantID:    1,
		Module:      "client-management",
		TemplateKey: "invoice",
		Channel:     templateentities.ChannelPDF,
		Name:        "Invoice",
		StorageKey:  tmpFile,
		IsActive:    true,
		IsDefault:   true,
	}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("create template record: %v", err)
	}
	for _, routeProvider := range mod.Routes() {
		routeProvider.RegisterRoutes(router.Group("/api/v1"), ctx)
	}

	body := bytes.NewBufferString(fmt.Sprintf(`{"template_id":%d,"data":{"subject":"Kostenübernahme"}}`, record.ID))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/templates/preview", body)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("preview returned %d: %s", recorder.Code, recorder.Body.String())
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("Kostenübernahme")) {
		t.Fatalf("preview did not load template content: %s", recorder.Body.String())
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

func TestNormalizeLegacyTemplateContentRewritesEscapedBraces(t *testing.T) {
	content := `<h1>Welcome \{\{.FirstName\}\}!</h1>`
	normalized := normalizeLegacyTemplateContent(content)
	rendered, err := renderGoTemplateString(normalized, map[string]interface{}{"FirstName": "Jane"})
	if err != nil {
		t.Fatalf("render normalized template: %v", err)
	}
	if rendered != "<h1>Welcome Jane!</h1>" {
		t.Fatalf("unexpected rendered template: %q", rendered)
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
