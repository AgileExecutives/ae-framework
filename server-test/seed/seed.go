package seed

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	internalmodels "github.com/AgileExecutives/ae-framework/serverbase/internal/models"
	orgservices "github.com/AgileExecutives/ae-framework/serverbase/internal/organizations/services"
	internalservices "github.com/AgileExecutives/ae-framework/serverbase/internal/services"
	userservices "github.com/AgileExecutives/ae-framework/serverbase/modules/user/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/utils"
	saasmodels "github.com/AgileExecutives/ae-framework/shared-modules/saas-base/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// RunIfEmpty bootstraps the server-test database only when no users exist.
func RunIfEmpty(db *gorm.DB, ctx core.ModuleContext) error {
	var userCount int64
	if err := db.Model(&internalmodels.User{}).Count(&userCount).Error; err != nil {
		return fmt.Errorf("failed to check users table: %w", err)
	}
	if userCount > 0 {
		ctx.Logger.Info("server-test seed skipped", "users", userCount)
		return nil
	}

	plan, err := seedPlan(db)
	if err != nil {
		return err
	}
	customer, err := seedCustomer(db, plan.ID)
	if err != nil {
		return err
	}
	tenant, err := seedTenant(ctx, customer.ID)
	if err != nil {
		return err
	}
	organization, err := seedOrganization(db, ctx, tenant.ID)
	if err != nil {
		return err
	}
	user, password, err := seedAdminUser(ctx, tenant.ID, organization.ID)
	if err != nil {
		return err
	}

	ctx.Logger.Info("Server Test Seed completed",
		"user", user.Email,
		"password", maskPassword(password),
		"tenant_id", tenant.ID,
		"organization_id", organization.ID,
	)
	return nil
}

func seedPlan(db *gorm.DB) (saasmodels.Plan, error) {
	var plan saasmodels.Plan
	err := db.Where("slug = ?", "admin").First(&plan).Error
	if err == nil {
		return plan, nil
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return saasmodels.Plan{}, fmt.Errorf("failed to look up admin plan: %w", err)
	}

	plan = saasmodels.Plan{
		Name:          "Default Admin Plan",
		Slug:          "admin",
		Description:   "Default Admin Plan",
		Price:         0,
		Currency:      "EUR",
		InvoicePeriod: "monthly",
		MaxUsers:      100,
		MaxClients:    100,
		Features:      `{"tier":"admin"}`,
		Active:        false,
	}
	if err := db.Create(&plan).Error; err != nil {
		return saasmodels.Plan{}, fmt.Errorf("failed to create admin plan: %w", err)
	}
	return plan, nil
}

func seedCustomer(db *gorm.DB, planID uint) (saasmodels.Customer, error) {
	email := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if email == "" {
		email = strings.TrimSpace(os.Getenv("ADMIN_USER"))
	}
	if email == "" {
		email = "testuser@unburdy.de"
	}

	var customer saasmodels.Customer
	err := db.Where("email = ?", email).First(&customer).Error
	if err == nil {
		return customer, nil
	}
	if err != nil && err != gorm.ErrRecordNotFound {
		return saasmodels.Customer{}, fmt.Errorf("failed to look up admin customer: %w", err)
	}

	customer = saasmodels.Customer{
		Name:     "Admin",
		Email:    email,
		PlanID:   planID,
		TenantID: 1,
		Status:   "active",
		Active:   true,
	}
	if err := db.Create(&customer).Error; err != nil {
		return saasmodels.Customer{}, fmt.Errorf("failed to create admin customer: %w", err)
	}
	return customer, nil
}

func seedTenant(ctx core.ModuleContext, customerID uint) (*internalmodels.Tenant, error) {
	raw, ok := ctx.Services.Get("tenant_service")
	if !ok {
		return nil, fmt.Errorf("tenant_service is not registered")
	}
	tenantService, ok := raw.(*internalservices.TenantService)
	if !ok {
		return nil, fmt.Errorf("tenant_service has unexpected type %T", raw)
	}

	var tenantName = strings.TrimSpace(os.Getenv("TENANT_NAME"))
	if tenantName == "" {
		tenantName = "Admin Tenant"
	}
	slug := utils.GenerateSlug(tenantName)

	var existing internalmodels.Tenant
	if err := ctx.DB.Where("slug = ?", slug).First(&existing).Error; err == nil {
		return &existing, nil
	} else if err != gorm.ErrRecordNotFound {
		return nil, fmt.Errorf("failed to look up seeded tenant: %w", err)
	}

	tenant, err := tenantService.CreateTenantWithoutBucket(context.Background(), internalmodels.TenantCreateRequest{
		CustomerID: customerID,
		Name:       tenantName,
		Slug:       slug,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create seeded tenant: %w", err)
	}
	return tenant, nil
}

func seedOrganization(db *gorm.DB, ctx core.ModuleContext, tenantID uint) (*internalmodels.Organization, error) {
	var organization internalmodels.Organization
	if err := db.Where("tenant_id = ?", tenantID).First(&organization).Error; err == nil {
		return &organization, nil
	} else if err != gorm.ErrRecordNotFound {
		return nil, fmt.Errorf("failed to look up seeded organization: %w", err)
	}

	service := orgservices.NewOrganizationService(db)
	organizationName := strings.TrimSpace(os.Getenv("TENANT_NAME"))
	if organizationName == "" {
		organizationName = "Admin Tenant"
	}
	email := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	if email == "" {
		email = strings.TrimSpace(os.Getenv("ADMIN_USER"))
	}
	if email == "" {
		email = "testuser@unburdy.de"
	}
	created, err := service.CreateOrganization(internalmodels.CreateOrganizationRequest{
		Name:  organizationName,
		Email: email,
	}, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to create seeded organization: %w", err)
	}
	return created, nil
}

func seedAdminUser(ctx core.ModuleContext, tenantID, organizationID uint) (*internalmodels.User, string, error) {
	raw, ok := ctx.Services.Get("auth")
	if !ok {
		return nil, "", fmt.Errorf("auth service is not registered")
	}
	authService, ok := raw.(*userservices.AuthService)
	if !ok {
		return nil, "", fmt.Errorf("auth service has unexpected type %T", raw)
	}

	name := strings.TrimSpace(os.Getenv("ADMIN_NAME"))
	email := strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))
	password := os.Getenv("ADMIN_PASSWORD")
	if email == "" {
		email = strings.TrimSpace(os.Getenv("ADMIN_USER"))
	}
	if email == "" {
		email = "testuser@unburdy.de"
	}
	if password == "" {
		password = "newpass123"
	}
	if name == "" {
		name = "Testuser"
	}

	username := strings.TrimSpace(strings.Split(email, "@")[0])
	if username == "" {
		username = "admin"
	}
	firstName, lastName := splitAdminName(name)
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", fmt.Errorf("failed to hash admin password: %w", err)
	}
	now := time.Now()

	user := &internalmodels.User{
		Username:        username,
		Email:           email,
		PasswordHash:    string(hashedPassword),
		FirstName:       firstName,
		LastName:        lastName,
		TenantID:        tenantID,
		OrganizationID:  organizationID,
		Role:            "admin",
		Active:          true,
		EmailVerified:   true,
		EmailVerifiedAt: &now,
	}
	if err := authService.SaveUser(context.Background(), user); err != nil {
		return nil, "", fmt.Errorf("failed to create seeded admin user: %w", err)
	}
	return user, password, nil
}

func splitAdminName(name string) (string, string) {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return "Admin", "User"
	}
	if len(parts) == 1 {
		return parts[0], ""
	}
	return parts[0], strings.Join(parts[1:], " ")
}

func maskPassword(password string) string {
	if password == "" {
		return "<empty>"
	}
	return "********"
}
