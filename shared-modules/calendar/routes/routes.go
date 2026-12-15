package routes

import (
	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"github.com/gin-gonic/gin"

	"github.com/AgileExecutives/ae-framework/shared-modules/calendar/handlers"
)

// RouteProvider provides routing functionality for calendar management
type RouteProvider struct{ calendarHandler *handlers.CalendarHandler }

// NewRouteProvider creates a new route provider
func NewRouteProvider(calendarHandler *handlers.CalendarHandler) *RouteProvider {
	return &RouteProvider{calendarHandler: calendarHandler}
}

// RegisterRoutes registers the calendar management routes with the provided router group
func (rp *RouteProvider) RegisterRoutes(router *gin.RouterGroup, ctx core.ModuleContext) {
	// Calendar CRUD endpoints (authenticated)
	calendar := router.Group("/calendars")
	calendar.Use(ctx.Auth.RequireAuth())
	{
		calendar.POST("", rp.calendarHandler.CreateCalendar)
		calendar.GET("", rp.calendarHandler.GetCalendarsWithMetadata)
		calendar.GET("/:id", rp.calendarHandler.GetCalendar)
		calendar.PUT("/:id", rp.calendarHandler.UpdateCalendar)
		calendar.DELETE("/:id", rp.calendarHandler.DeleteCalendar)

		// Specialized calendar endpoints
		calendar.GET("/week", rp.calendarHandler.GetCalendarWeekView)
		calendar.GET("/year", rp.calendarHandler.GetCalendarYearView)
		calendar.POST("/:id/import_holidays", rp.calendarHandler.ImportHolidays)
		calendar.POST("/:id/ical/preview", rp.calendarHandler.PreviewICAL)
		calendar.POST("/:id/ical/import", rp.calendarHandler.CommitICAL)
	}

	// Calendar Entry CRUD endpoints (authenticated)
	entries := router.Group("/calendar-entries")
	entries.Use(ctx.Auth.RequireAuth())
	{
		entries.POST("", rp.calendarHandler.CreateCalendarEntry)
		entries.GET("", rp.calendarHandler.GetAllCalendarEntries)
		entries.GET("/:id", rp.calendarHandler.GetCalendarEntry)
		entries.PUT("/:id", rp.calendarHandler.UpdateCalendarEntry)
		entries.DELETE("/:id", rp.calendarHandler.DeleteCalendarEntry)
	}

	// Calendar Series CRUD endpoints (authenticated)
	series := router.Group("/calendar-series")
	series.Use(ctx.Auth.RequireAuth())
	{
		series.POST("", rp.calendarHandler.CreateCalendarSeries)
		series.GET("", rp.calendarHandler.GetAllCalendarSeries)
		series.GET("/:id", rp.calendarHandler.GetCalendarSeries)
		series.PUT("/:id", rp.calendarHandler.UpdateCalendarSeries)
		series.DELETE("/:id", rp.calendarHandler.DeleteCalendarSeries)
	}

	// External Calendar CRUD endpoints (authenticated)
	external := router.Group("/external-calendars")
	external.Use(ctx.Auth.RequireAuth())
	{
		external.POST("", rp.calendarHandler.CreateExternalCalendar)
		external.GET("", rp.calendarHandler.GetAllExternalCalendars)
		external.GET("/:id", rp.calendarHandler.GetExternalCalendar)
		external.PUT("/:id", rp.calendarHandler.UpdateExternalCalendar)
		external.DELETE("/:id", rp.calendarHandler.DeleteExternalCalendar)
	}
}

// GetPrefix returns the route prefix for calendar management endpoints
func (rp *RouteProvider) GetPrefix() string { return "" }

// GetMiddleware returns middleware to apply to all routes
func (rp *RouteProvider) GetMiddleware() []gin.HandlerFunc { return nil }

// GetSwaggerTags returns swagger tags for the routes
func (rp *RouteProvider) GetSwaggerTags() []string {
	return []string{"calendar", "calendar-entries", "calendar-series", "external-calendars", "calendar-views", "calendar-availability", "calendar-utilities"}
}
