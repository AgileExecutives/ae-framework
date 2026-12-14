package repo

import (
	"context"
	"testing"

	"github.com/AgileExecutives/ae-framework/serverbase/internal/models"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestGormOrganizationRepoListByTenantUsesStableColumns(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&models.Organization{}))
	require.NoError(t, db.Create(&models.Organization{
		TenantID:         42,
		Name:             "Tenant Organization",
		BankAccountOwner: "Musterpraxis",
		BankAccountBank:  "Musterbank",
		BankAccountBIC:   "MUSTDEFF",
		BankAccountIBAN:  "DE89370400440532013000",
	}).Error)

	repository := NewGormOrganizationRepo(db)
	organizations, total, err := repository.ListByTenant(context.Background(), 0, 10, 42)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, organizations, 1)
	require.Equal(t, "Tenant Organization", organizations[0].Name)
	require.Equal(t, "Musterpraxis", organizations[0].BankAccountOwner)
}
