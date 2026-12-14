package repo

import (
	"context"

	"github.com/AgileExecutives/ae-framework/serverbase/internal/models"
	"gorm.io/gorm"
)

type GormOrganizationRepo struct{ db *gorm.DB }

func NewGormOrganizationRepo(db *gorm.DB) *GormOrganizationRepo { return &GormOrganizationRepo{db: db} }

func (r *GormOrganizationRepo) Create(ctx context.Context, o *models.Organization) error {
	return r.db.WithContext(ctx).Create(o).Error
}

func (r *GormOrganizationRepo) GetByID(ctx context.Context, id, tenantID uint) (*models.Organization, error) {
	var org models.Organization
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&org).Error; err != nil {
		return nil, err
	}
	return &org, nil
}

func (r *GormOrganizationRepo) GetByIDPublic(ctx context.Context, id uint) (*models.Organization, error) {
	var org models.Organization
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&org).Error; err != nil {
		return nil, err
	}
	return &org, nil
}

func (r *GormOrganizationRepo) ListByTenant(ctx context.Context, offset, limit int, tenantID uint) ([]models.Organization, int64, error) {
	var organizations []models.Organization
	var total int64
	if err := r.db.WithContext(ctx).Model(&models.Organization{}).Where("tenant_id = ?", tenantID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := r.db.WithContext(ctx).
		Select(
			"id", "tenant_id", "name", "owner_name", "owner_title",
			"street_address", "zip", "city", "email", "phone",
			"tax_id", "tax_rate", "tax_ust_id", "unit_price",
			"bank_account_owner", "bank_account_bank", "bank_account_bic", "bank_account_iban",
			"additional_payment_methods", "invoice_content", "legal_notice_url",
			"privacy_policy_url", "logo_content_type", "logo_print_content_type",
			"created_at", "updated_at", "deleted_at",
		).
		Where("tenant_id = ?", tenantID).
		Offset(offset).
		Limit(limit).
		Find(&organizations).Error; err != nil {
		return nil, 0, err
	}
	return organizations, total, nil
}

func (r *GormOrganizationRepo) Update(ctx context.Context, o *models.Organization) error {
	return r.db.WithContext(ctx).Save(o).Error
}

func (r *GormOrganizationRepo) Delete(ctx context.Context, id, tenantID uint) error {
	result := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&models.Organization{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
