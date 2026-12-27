package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"time"

	templateentities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// Template represents a minimal template metadata struct
type Template struct {
	ID   uint
	Name string
}

type TemplateStorage interface {
	StoreTemplate(ctx context.Context, tenantID uint, key string, content string) error
	RetrieveTemplate(ctx context.Context, tenantID uint, key string) ([]byte, error)
}

// TemplateService provides template rendering and retrieval.
type TemplateService struct {
	db      *gorm.DB
	storage TemplateStorage
}

func NewTemplateService(args ...interface{}) *TemplateService {
	s := &TemplateService{}
	for _, arg := range args {
		if db, ok := arg.(*gorm.DB); ok {
			s.db = db
		}
		if storage, ok := arg.(TemplateStorage); ok {
			s.storage = storage
		}
	}
	return s
}

func (s *TemplateService) RenderTemplate(ctx context.Context, tenantID uint, templateID uint, data interface{}) (string, error) {
	if s.db == nil {
		return "", fmt.Errorf("template service database is not configured")
	}
	var record templateentities.Template
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", templateID, tenantID).First(&record).Error; err != nil {
		return "", fmt.Errorf("template not found: %w", err)
	}
	content := ""
	if record.StorageKey != "" {
		if s.storage != nil {
			if data, err := s.storage.RetrieveTemplate(ctx, tenantID, record.StorageKey); err == nil {
				content = string(data)
			}
		}
	}
	if strings.TrimSpace(content) == "" && record.StorageKey != "" {
		candidates := []string{
			record.StorageKey,
			filepath.Join("startupseed", "pdf_templates", filepath.Base(record.StorageKey)),
			filepath.Join("..", "backend", "startupseed", "pdf_templates", filepath.Base(record.StorageKey)),
			filepath.Join("..", "..", "unburdy", "backend", "startupseed", "pdf_templates", filepath.Base(record.StorageKey)),
			filepath.Join("startupseed", "email_templates", filepath.Base(record.StorageKey)),
			filepath.Join("..", "backend", "startupseed", "email_templates", filepath.Base(record.StorageKey)),
			filepath.Join("..", "..", "server-test", "templates", filepath.Base(record.StorageKey)),
			filepath.Join("..", "server-test", "templates", filepath.Base(record.StorageKey)),
			filepath.Join("server-test", "templates", filepath.Base(record.StorageKey)),
		}
		for _, candidate := range candidates {
			if b, err := os.ReadFile(candidate); err == nil {
				content = string(b)
				break
			}
		}
	}
	if strings.TrimSpace(content) == "" {
		return "", fmt.Errorf("template content is empty")
	}
	tmpl, err := template.New(record.Name).Option("missingkey=zero").Parse(content)
	if err != nil {
		return "", fmt.Errorf("parse template: %w", err)
	}
	renderData := data
	if record.Channel == templateentities.ChannelEmail {
		renderData = emailTemplateDataForRender(data)
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, renderData); err != nil {
		return "", fmt.Errorf("render template: %w", err)
	}
	rendered := buf.String()
	if record.Channel == templateentities.ChannelEmail {
		logoCID := ""
		switch value := data.(type) {
		case map[string]interface{}:
			if logo, ok := value["Logo"].(map[string]interface{}); ok {
				logoCID, _ = logo["cid_url"].(string)
			}
		}
		if logoCID != "" {
			rendered = strings.ReplaceAll(rendered, `src="#ZgotmplZ"`, `src="cid:organization-logo"`)
			rendered = strings.ReplaceAll(rendered, `SRC="#ZgotmplZ"`, `SRC="cid:organization-logo"`)
		}
		if logoCID != "" && !strings.Contains(rendered, "cid:organization-logo") {
			logoHTML := fmt.Sprintf(`<div style="text-align:center;margin-bottom:16px"><img src="%s" alt="Organization logo" style="max-width:200px;max-height:80px;object-fit:contain"></div>`, logoCID)
			if index := strings.Index(strings.ToLower(rendered), "<body"); index >= 0 {
				bodyEnd := strings.Index(rendered[index:], ">")
				if bodyEnd >= 0 {
					insertAt := index + bodyEnd + 1
					rendered = rendered[:insertAt] + logoHTML + rendered[insertAt:]
				}
			} else {
				rendered = logoHTML + rendered
			}
		}
	}
	return rendered, nil
}

func emailTemplateDataForRender(data interface{}) interface{} {
	values, ok := data.(map[string]interface{})
	if !ok {
		return data
	}

	renderValues := make(map[string]interface{}, len(values))
	for key, value := range values {
		renderValues[key] = value
	}

	if logo, ok := values["Logo"].(map[string]interface{}); ok {
		renderLogo := make(map[string]interface{}, len(logo))
		for key, value := range logo {
			renderLogo[key] = value
		}
		if cidURL, ok := logo["cid_url"].(string); ok && strings.HasPrefix(cidURL, "cid:") {
			renderLogo["cid_url"] = template.URL(cidURL)
		}
		renderValues["Logo"] = renderLogo
	}

	return renderValues
}

func (s *TemplateService) GetTemplate(ctx context.Context, tenantID uint, templateID uint) (*Template, error) {
	if s.db == nil {
		return nil, fmt.Errorf("template service database is not configured")
	}
	var record templateentities.Template
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", templateID, tenantID).First(&record).Error; err != nil {
		return nil, err
	}
	return &Template{ID: record.ID, Name: record.Name}, nil
}

// ListTemplates supports the legacy seed signature and the simple service call:
// arguments may be organization, channel, templateType, active, page, pageSize.
func (s *TemplateService) ListTemplates(ctx context.Context, tenantID uint, args ...interface{}) ([]templateentities.Template, int64, error) {
	if s.db == nil {
		return nil, 0, fmt.Errorf("template service database is not configured")
	}
	query := s.db.WithContext(ctx).Model(&templateentities.Template{}).Where("tenant_id = ?", tenantID)
	if len(args) > 1 {
		if channel, ok := args[1].(string); ok && channel != "" {
			query = query.Where("LOWER(channel) = ?", strings.ToLower(channel))
		}
	}
	if len(args) > 2 {
		if templateType, ok := args[2].(string); ok && templateType != "" {
			query = query.Where("LOWER(template_type) = ?", strings.ToLower(templateType))
		}
	}
	if len(args) > 3 {
		if active, ok := args[3].(*bool); ok && active != nil {
			query = query.Where("is_active = ?", *active)
		}
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	page, pageSize := 1, 100
	if len(args) > 4 {
		if value, ok := args[4].(int); ok && value > 0 {
			page = value
		}
	}
	if len(args) > 5 {
		if value, ok := args[5].(int); ok && value > 0 {
			pageSize = value
		}
	}
	var templates []templateentities.Template
	if err := query.Offset((page - 1) * pageSize).Limit(pageSize).Order("id ASC").Find(&templates).Error; err != nil {
		return nil, 0, err
	}
	return templates, count, nil
}

// CreateTemplateRequest represents the payload used to create a new template
// in migration/bootstrapping code. Kept lightweight for compatibility.
type CreateTemplateRequest struct {
	TenantID       uint
	OrganizationID *uint
	Module         string
	TemplateKey    string
	Channel        string
	TemplateType   string
	Name           string
	Description    string
	Subject        *string
	Content        string
	IsActive       bool
	IsDefault      bool
	Language       string
}

// CreateTemplate persists a template and its content.
func (s *TemplateService) CreateTemplate(ctx context.Context, req *CreateTemplateRequest) (*templateentities.Template, error) {
	if s.db == nil {
		return nil, fmt.Errorf("template service database is not configured")
	}

	storageKey := ""
	if strings.TrimSpace(req.Content) != "" {
		filename := fmt.Sprintf("templates/template_%d.html", time.Now().UnixNano())
		if s.storage != nil {
			if err := s.storage.StoreTemplate(ctx, req.TenantID, filename, req.Content); err != nil {
				return nil, fmt.Errorf("store template in tenant bucket: %w", err)
			}
		} else {
			dir := filepath.Join("server-test", "templates")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
			filename = filepath.Join(dir, fmt.Sprintf("template_%d.html", time.Now().UnixNano()))
			if err := os.WriteFile(filename, []byte(req.Content), 0o644); err != nil {
				return nil, err
			}
		}
		storageKey = filename
	}

	record := templateentities.Template{
		TenantID:       req.TenantID,
		OrganizationID: req.OrganizationID,
		Module:         req.Module,
		TemplateKey:    req.TemplateKey,
		Channel:        templateentities.Channel(strings.ToUpper(req.Channel)),
		TemplateType:   req.TemplateType,
		Name:           req.Name,
		Description:    req.Description,
		StorageKey:     storageKey,
		Version:        1,
		IsActive:       req.IsActive,
		IsDefault:      req.IsDefault,
		Language:       "de",
		Subject:        req.Subject,
	}
	if err := s.db.WithContext(ctx).Create(&record).Error; err != nil {
		return nil, err
	}
	return &record, nil
}

// CopyTemplatesFromTenant2Org2 copies default templates from tenant 2/org 2 to a new org.
// This is a lightweight stub used by the server-test harness.
func (s *TemplateService) CopyTemplatesFromTenant2Org2(ctx context.Context, tenantID uint, orgID uint) error {
	// In the real implementation this would duplicate templates and storage entries.
	return nil
}

// ContractRegistrar is a helper for registering template contracts.
type ContractRegistrar struct {
	db *gorm.DB
}

// NewContractRegistrar creates a new ContractRegistrar bound to a DB.
func NewContractRegistrar(db *gorm.DB) *ContractRegistrar { return &ContractRegistrar{db: db} }

// RegisterContractFromFile reads a JSON contract file and inserts a
// TemplateContract record if one does not already exist for the module/key.
func (r *ContractRegistrar) RegisterContractFromFile(tenantID uint, module string, path string) error {
	if r.db == nil {
		return fmt.Errorf("contract registrar has no db")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read contract file %s: %w", path, err)
	}
	return r.RegisterContractFromBytes(tenantID, module, path, b)
}

// RegisterContractFromBytes parses the provided JSON bytes and inserts a
// TemplateContract record if one does not already exist for the tenant/module/key.
func (r *ContractRegistrar) RegisterContractFromBytes(tenantID uint, module string, pathOrHint string, b []byte) error {
	if r.db == nil {
		return fmt.Errorf("contract registrar has no db")
	}

	// Try to parse the file as generic JSON
	var payload map[string]interface{}
	if err := json.Unmarshal(b, &payload); err != nil {
		// If not an object, treat entire file as the variable schema
		payload = map[string]interface{}{"_raw": nil}
	}
	// Derive template key: prefer explicit fields, otherwise filename minus suffix
	var templateKey string
	if v, ok := payload["template_key"].(string); ok && v != "" {
		templateKey = v
	} else if v, ok := payload["templateKey"].(string); ok && v != "" {
		templateKey = v
	} else {
		base := filepath.Base(pathOrHint)
		templateKey = strings.TrimSuffix(base, "-contract.json")
		templateKey = strings.TrimSuffix(templateKey, ".json")
	}

	// Extract variable schema: look for common keys, otherwise assume whole file is schema
	var variableSchema datatypes.JSON
	if v, ok := payload["variable_schema"]; ok {
		if bs, err := json.Marshal(v); err == nil {
			variableSchema = datatypes.JSON(bs)
		}
	} else if v, ok := payload["variableSchema"]; ok {
		if bs, err := json.Marshal(v); err == nil {
			variableSchema = datatypes.JSON(bs)
		}
	} else if _, hasType := payload["type"]; hasType {
		// treat the whole document as the schema
		variableSchema = datatypes.JSON(b)
	} else {
		// fallback empty object
		variableSchema = datatypes.JSON([]byte(`{}`))
	}

	// Extract default sample data if present
	var defaultSample datatypes.JSON
	if v, ok := payload["default_sample_data"]; ok {
		if bs, err := json.Marshal(v); err == nil {
			defaultSample = datatypes.JSON(bs)
		}
	} else if v, ok := payload["defaultSampleData"]; ok {
		if bs, err := json.Marshal(v); err == nil {
			defaultSample = datatypes.JSON(bs)
		}
	} else if v, ok := payload["example"]; ok {
		if bs, err := json.Marshal(v); err == nil {
			defaultSample = datatypes.JSON(bs)
		}
	} else {
		defaultSample = datatypes.JSON([]byte(`{}`))
	}

	// Check existing contract for this tenant
	var existing templateentities.TemplateContract
	err := r.db.Where("tenant_id = ? AND module = ? AND template_key = ?", tenantID, module, templateKey).First(&existing).Error
	if err == nil {
		existing.VariableSchema = variableSchema
		existing.DefaultSampleData = defaultSample
		existing.UpdatedAt = time.Now()
		if err := r.db.Save(&existing).Error; err != nil {
			return fmt.Errorf("update contract %s/%s: %w", module, templateKey, err)
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return fmt.Errorf("look up existing contract: %w", err)
	}

	// Insert contract
	contract := templateentities.TemplateContract{
		TenantID:          tenantID,
		Module:            module,
		TemplateKey:       templateKey,
		VariableSchema:    variableSchema,
		DefaultSampleData: defaultSample,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	if err := r.db.Create(&contract).Error; err != nil {
		return fmt.Errorf("create contract %s/%s: %w", module, templateKey, err)
	}
	return nil
}
