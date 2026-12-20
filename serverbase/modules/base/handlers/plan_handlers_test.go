package handlers_test

import (
	"net/http"
	"testing"

	"github.com/AgileExecutives/ae-framework/serverbase/modules/base/handlers"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/base/models"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/base/repo"
	"github.com/AgileExecutives/ae-framework/serverbase/modules/base/services"
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/testutils"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreatePlanAllowsZeroPrice(t *testing.T) {
	db := testutils.SetupTestDB(t)
	defer testutils.CleanupTestDB(db)
	require.NoError(t, db.AutoMigrate(&models.Plan{}))

	planRepo := repo.NewGormPlanRepo(db)
	planService := services.NewPlanService(planRepo)
	planHandlers := handlers.NewPlanHandlers(planService)
	router := testutils.SetupTestRouter()
	router.POST("/plans", planHandlers.CreatePlan)

	payload := models.PlanRequest{
		Name:          "Free",
		Slug:          "free",
		Price:         0,
		Currency:      "EUR",
		InvoicePeriod: "monthly",
	}
	response := testutils.MakeJSONRequest(t, router, http.MethodPost, "/plans", payload)
	assert.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	assert.Contains(t, response.Body.String(), `"slug":"free"`)
}
