package startup

import (
	"fmt"

	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
)

// RegisterAllContracts registers all module contracts with the template system.
// Variant 2: modules may implement an optional method `RegisterContracts(ctx core.ModuleContext, tenantID uint) error`.
func RegisterAllContracts(ctx core.ModuleContext) error {
	db := ctx.DB
	fmt.Println("🔧 Registering template contracts for all tenants...")

	// Get all tenants from database
	var tenants []struct{ ID uint }
	if err := db.Table("tenants").Select("id").Where("deleted_at IS NULL").Find(&tenants).Error; err != nil {
		return fmt.Errorf("failed to fetch tenants: %w", err)
	}

	fmt.Printf("Found %d tenants for contract registration\n", len(tenants))

	// Iterate tenants and invoke per-module registration when implemented.
	for _, tenant := range tenants {
		fmt.Printf("📝 Registering contracts for tenant ID: %d\n", tenant.ID)

		// Iterate all registered modules and call RegisterContracts if available
		if ctx.ModuleRegistry != nil {
			modules := ctx.ModuleRegistry.GetAll()
			for _, mod := range modules {
				if rc, ok := mod.(interface {
					RegisterContracts(core.ModuleContext, uint) error
				}); ok {
					if err := rc.RegisterContracts(ctx, tenant.ID); err != nil {
						return fmt.Errorf("module %s RegisterContracts: %w", mod.Name(), err)
					}
				}
			}
		}

	}

	// Verify contracts were created
	var contractCount int64
	db.Table("template_contracts").Count(&contractCount)
	fmt.Printf("✅ All contracts registered successfully - Total contracts in database: %d\n", contractCount)
	return nil
}

// RegisterContractsForTenant registers contracts for a single tenant. This
// centralizes the per-tenant registration logic so it can be reused from the
// tenant post-create hook or admin endpoints.
func RegisterContractsForTenant(ctx core.ModuleContext, tenantID uint) error {
	// Iterate all registered modules and call RegisterContracts if available
	modules := ctx.ModuleRegistry.GetAll()
	for _, mod := range modules {
		if rc, ok := mod.(interface {
			RegisterContracts(core.ModuleContext, uint) error
		}); ok {
			if err := rc.RegisterContracts(ctx, tenantID); err != nil {
				return fmt.Errorf("module %s RegisterContracts: %w", mod.Name(), err)
			}
		}
	}

	// Module-owned contract registration is the only supported mechanism.

	return nil
}
