package services

import (
	"context"
	"html/template"
	"strings"
	"testing"

	templateentities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type testTemplateStorage struct {
	content []byte
}

func (s testTemplateStorage) StoreTemplate(context.Context, uint, string, string) error {
	return nil
}

func (s testTemplateStorage) RetrieveTemplate(context.Context, uint, string) ([]byte, error) {
	return s.content, nil
}

func TestEmailTemplateDataForRenderPreservesCIDURL(t *testing.T) {
	data := emailTemplateDataForRender(map[string]interface{}{
		"Logo": map[string]interface{}{
			"cid_url": "cid:organization-logo",
		},
	})

	tmpl, err := template.New("email").Parse(`<img src="{{.Logo.cid_url}}" alt="logo">`)
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}

	var rendered strings.Builder
	if err := tmpl.Execute(&rendered, data); err != nil {
		t.Fatalf("render template: %v", err)
	}
	if !strings.Contains(rendered.String(), `src="cid:organization-logo"`) {
		t.Fatalf("CID URL was sanitized: %s", rendered.String())
	}
	if strings.Contains(rendered.String(), "#ZgotmplZ") {
		t.Fatalf("CID URL unexpectedly became #ZgotmplZ: %s", rendered.String())
	}
}

func TestRenderTemplateRepairsSanitizedCIDURL(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:template-cid-render?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	if err := db.AutoMigrate(&templateentities.Template{}); err != nil {
		t.Fatalf("migrate template: %v", err)
	}

	record := templateentities.Template{
		TenantID:    1,
		Module:      "client-management",
		TemplateKey: "client_registration_email_verification",
		Channel:     templateentities.ChannelEmail,
		Name:        "registration-email",
		StorageKey:  "registration-email.html",
	}
	if err := db.Create(&record).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}

	storage := testTemplateStorage{
		content: []byte(`<html><body><img src="{{.Logo.cid_url}}" alt="logo"></body></html>`),
	}
	svc := NewTemplateService(db, storage)
	rendered, err := svc.RenderTemplate(context.Background(), 1, record.ID, map[string]interface{}{
		"Logo": map[string]interface{}{
			"cid_url": "cid:organization-logo",
		},
	})
	if err != nil {
		t.Fatalf("render template: %v", err)
	}
	if strings.Contains(rendered, "#ZgotmplZ") {
		t.Fatalf("CID URL was sanitized: %s", rendered)
	}
	if strings.Count(rendered, "cid:organization-logo") != 1 {
		t.Fatalf("expected one inline logo, got: %s", rendered)
	}
}
