package startup_test

import (
	"os"
	"path/filepath"
	"testing"

	modulePackage "github.com/AgileExecutives/ae-framework/serverbase/module"
	templateModule "github.com/AgileExecutives/ae-framework/serverbase/modules/templates"
	templateEntities "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/entities"
	templateServices "github.com/AgileExecutives/ae-framework/serverbase/modules/templates/services"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/user"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	startupPackage "github.com/AgileExecutives/ae-framework/serverbase/pkg/startup"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestTenantCreationRegistersModuleContractsAndDefaultTemplates(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&templateEntities.Template{},
		&templateEntities.TemplateContract{},
	))
	require.NoError(t, db.Exec(`CREATE TABLE tenants (id integer primary key, deleted_at datetime)`).Error)
	require.NoError(t, db.Exec(`INSERT INTO tenants (id) VALUES (42)`).Error)

	previousDir, err := os.Getwd()
	require.NoError(t, err)
	root := filepath.Clean(filepath.Join(previousDir, "..", "..", ".."))
	require.NoError(t, os.Chdir(root))
	t.Cleanup(func() {
		_ = os.Chdir(previousDir)
	})

	registry := core.NewModuleRegistry()
	modules := []core.Module{
		user.NewUserModule(),
		templateModule.NewTemplatesModule(),
		modulePackage.NewAdapterModule("booking", "1.0.0", nil, modulePackage.WithContractRegistration(func(ctx core.ModuleContext, tenantID uint) error {
			registrar := templateServices.NewContractRegistrar(ctx.DB)
			content := []byte(`{"type":"object","properties":{"Booking":{"type":"object"}},"template_key":"booking_confirmation","default_sample_data":{"Booking":{"name":"Test"}}}`)
			return registrar.RegisterContractFromBytes(tenantID, "booking", "booking_confirmation-contract.json", content)
		})),
		modulePackage.NewAdapterModule("invoice", "1.0.0", nil, modulePackage.WithContractRegistration(func(ctx core.ModuleContext, tenantID uint) error {
			registrar := templateServices.NewContractRegistrar(ctx.DB)
			content := []byte(`{"type":"object","properties":{"Invoice":{"type":"object"}},"template_key":"invoice","default_sample_data":{"Invoice":{"number":"INV-2026-001"}}}`)
			return registrar.RegisterContractFromBytes(tenantID, "invoice", "invoice-contract.json", content)
		})),
	}
	for _, mod := range modules {
		require.NoError(t, registry.Register(mod))
	}

	ctx := core.ModuleContext{DB: db, ModuleRegistry: registry}
	require.NoError(t, startupPackage.RegisterContractsForTenant(ctx, 42))

	expectedContracts := []struct {
		module string
		key    string
	}{
		{module: "user", key: "welcome"},
		{module: "user", key: "password_reset"},
		{module: "booking", key: "booking_confirmation"},
		{module: "invoice", key: "invoice"},
	}
	for _, expected := range expectedContracts {
		var contract templateEntities.TemplateContract
		err := db.Where(
			"tenant_id = ? AND module = ? AND template_key = ?",
			42,
			expected.module,
			expected.key,
		).First(&contract).Error
		require.NoError(t, err, "missing contract %s/%s", expected.module, expected.key)
		assert.NotEmpty(t, contract.VariableSchema)
		assert.NotEmpty(t, contract.DefaultSampleData)
	}

	expectedTemplates := []struct {
		module  string
		key     string
		channel templateEntities.Channel
	}{
		{module: "user", key: "welcome", channel: templateEntities.ChannelEmail},
		{module: "user", key: "password_reset", channel: templateEntities.ChannelEmail},
	}
	for _, expected := range expectedTemplates {
		var template templateEntities.Template
		err := db.Where(
			"tenant_id = ? AND module = ? AND template_key = ?",
			42,
			expected.module,
			expected.key,
		).First(&template).Error
		require.NoError(t, err, "missing default template %s/%s", expected.module, expected.key)
		assert.True(t, template.IsActive)
		assert.True(t, template.IsDefault)
		assert.Equal(t, expected.channel, template.Channel)
		assert.NotEmpty(t, template.Variables)
		assert.NotEmpty(t, template.SampleData)

		var contract templateEntities.TemplateContract
		require.NoError(t, db.Where(
			"tenant_id = ? AND module = ? AND template_key = ?",
			42,
			expected.module,
			expected.key,
		).First(&contract).Error)
		assert.Equal(t, expected.key, template.TemplateKey)
		assert.Equal(t, expected.key, contract.TemplateKey)
	}
}
