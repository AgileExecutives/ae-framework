package services

import (
	"testing"
	"time"

	"github.com/AgileExecutives/ae-framework/shared-modules/booking/entities"
	"github.com/AgileExecutives/ae-framework/shared-modules/booking/repo"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetWeeklyAvailabilityWithFallback_TemplateHasAvailability(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	// Create template availability
	templateAvailability := entities.WeeklyAvailability{
		Monday: []entities.TimeRange{{Start: "09:00", End: "17:00"}},
		Friday: []entities.TimeRange{{Start: "10:00", End: "16:00"}},
	}

	result := service.getWeeklyAvailabilityWithFallback(1, 1, templateAvailability)

	// Should return template availability
	assert.Equal(t, 1, len(result.Monday))
	assert.Equal(t, "09:00", result.Monday[0].Start)
	assert.Equal(t, 1, len(result.Friday))
	assert.Equal(t, "10:00", result.Friday[0].Start)
}

func TestGetWeeklyAvailabilityWithFallback_AppliesTenantWorkingTime(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	err := db.Exec(`
		CREATE TABLE settings (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			domain TEXT,
			key TEXT,
			data JSON
		)
	`).Error
	require.NoError(t, err)

	schedule := []byte(`{"monday":{"enabled":true,"start":"10:00","end":"15:30"},"tuesday":{"enabled":true,"start":"09:00","end":"17:00"},"wednesday":{"enabled":true,"start":"09:00","end":"17:00"},"thursday":{"enabled":true,"start":"09:00","end":"17:00"},"friday":{"enabled":true,"start":"09:00","end":"17:00"},"saturday":{"enabled":false,"start":"","end":""},"sunday":{"enabled":false,"start":"","end":""}}`)
	require.NoError(t, db.Exec(
		`INSERT INTO settings (tenant_id, domain, key, data) VALUES (?, ?, ?, ?)`,
		1, "working_time", "schedule", schedule,
	).Error)

	templateAvailability := entities.WeeklyAvailability{
		Monday: []entities.TimeRange{{Start: "09:00", End: "17:00"}},
		Sunday: []entities.TimeRange{{Start: "09:00", End: "12:00"}},
	}

	result := service.getWeeklyAvailabilityWithFallback(1, 1, templateAvailability)

	require.Len(t, result.Monday, 1)
	assert.Equal(t, "10:00", result.Monday[0].Start)
	assert.Equal(t, "15:30", result.Monday[0].End)
	assert.Empty(t, result.Sunday)
}

func TestFilterHolidaySlots_PublicAndSchoolHolidays(t *testing.T) {
	bookingRepo := repo.NewInMemoryBookingRepo()
	publicDate := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC)
	schoolStart := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	schoolEnd := time.Date(2026, 12, 23, 23, 59, 59, 0, time.UTC)
	bookingRepo.SetHoliday(1, 1, "public_holiday", &publicDate, &publicDate)
	bookingRepo.SetHoliday(1, 1, "school_holiday", &schoolStart, &schoolEnd)

	service := NewFreeSlotsServiceWithRepo(bookingRepo)
	allowSchool := false
	template := &entities.BookingTemplate{AllowSchoolHolidays: &allowSchool}
	req := FreeSlotsRequest{
		CalendarID: 1,
		TenantID:   1,
		StartDate:  schoolStart,
		EndDate:    publicDate,
	}

	slots := []entities.TimeSlot{
		{StartTime: "2026-12-21T09:00:00Z"},
		{StartTime: "2026-12-24T09:00:00Z"},
		{StartTime: "2026-12-25T09:00:00Z"},
	}

	filtered := service.filterHolidaySlots(slots, req, template)
	require.Len(t, filtered, 1)
	assert.Equal(t, "2026-12-24T09:00:00Z", filtered[0].StartTime)

	allowSchool = true
	filtered = service.filterHolidaySlots(slots, req, template)
	require.Len(t, filtered, 2)
}

func TestCountAvailableRecurrences_SchoolHolidayPermission(t *testing.T) {
	bookingRepo := repo.NewInMemoryBookingRepo()
	service := NewFreeSlotsServiceWithRepo(bookingRepo)
	start := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	end := start.Add(time.Hour)
	schoolHolidayStart := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	schoolHolidayEnd := time.Date(2026, 12, 28, 23, 59, 59, 0, time.UTC)
	publicHolidayStart := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	publicHolidayEnd := time.Date(2027, 1, 4, 23, 59, 59, 0, time.UTC)

	allowSchool := true
	template := &entities.BookingTemplate{
		MaxSeriesBookings:   10,
		AllowSchoolHolidays: &allowSchool,
	}
	bookingRepo.SetHoliday(1, 1, "school_holiday", &schoolHolidayStart, &schoolHolidayEnd)
	bookingRepo.SetHoliday(1, 1, "public_holiday", &publicHolidayStart, &publicHolidayEnd)
	req := FreeSlotsRequest{CalendarID: 1, TenantID: 1}

	count := service.countAvailableRecurrences(
		start,
		end,
		time.Hour,
		entities.IntervalWeekly,
		template.MaxSeriesBookings,
		nil,
		time.UTC,
		template.BufferTime,
		template,
		req,
	)
	assert.Equal(t, 2, count)

	allowSchool = false
	count = service.countAvailableRecurrences(
		start,
		end,
		time.Hour,
		entities.IntervalWeekly,
		template.MaxSeriesBookings,
		nil,
		time.UTC,
		template.BufferTime,
		template,
		req,
	)
	assert.Equal(t, 1, count)
}

func TestGetWeeklyAvailabilityWithFallback_EmptyTemplateUsesCalendar(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	// Create a calendar with availability
	calendarAvailability := entities.WeeklyAvailability{
		Monday:  []entities.TimeRange{{Start: "08:00", End: "18:00"}},
		Tuesday: []entities.TimeRange{{Start: "09:00", End: "17:00"}},
	}

	// Insert calendar into database
	err := db.Exec(`
		CREATE TABLE calendars (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			weekly_availability JSON,
			deleted_at DATETIME
		)
	`).Error
	require.NoError(t, err)

	availJSON, _ := calendarAvailability.Value()
	err = db.Exec(`
		INSERT INTO calendars (id, tenant_id, weekly_availability)
		VALUES (?, ?, ?)
	`, 1, 1, availJSON).Error
	require.NoError(t, err)

	// Empty template availability
	emptyTemplate := entities.WeeklyAvailability{}

	result := service.getWeeklyAvailabilityWithFallback(1, 1, emptyTemplate)

	// Should use calendar availability
	assert.Equal(t, 1, len(result.Monday))
	assert.Equal(t, "08:00", result.Monday[0].Start)
	assert.Equal(t, 1, len(result.Tuesday))
	assert.Equal(t, "09:00", result.Tuesday[0].Start)
}

func TestGetWeeklyAvailabilityWithFallback_NoDataUsesDefault(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	// Create calendars table but no data
	err := db.Exec(`
		CREATE TABLE calendars (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			weekly_availability JSON,
			deleted_at DATETIME
		)
	`).Error
	require.NoError(t, err)

	// Empty template availability
	emptyTemplate := entities.WeeklyAvailability{}

	result := service.getWeeklyAvailabilityWithFallback(999, 1, emptyTemplate)

	// Should use default all-day availability
	assert.Equal(t, 1, len(result.Monday))
	assert.Equal(t, "00:00", result.Monday[0].Start)
	assert.Equal(t, "23:59", result.Monday[0].End)

	assert.Equal(t, 1, len(result.Tuesday))
	assert.Equal(t, "00:00", result.Tuesday[0].Start)

	assert.Equal(t, 1, len(result.Sunday))
	assert.Equal(t, "00:00", result.Sunday[0].Start)
	assert.Equal(t, "23:59", result.Sunday[0].End)
}

func TestHasAvailability(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	// Empty availability
	empty := entities.WeeklyAvailability{}
	assert.False(t, service.hasAvailability(empty))

	// Has Monday availability
	withMonday := entities.WeeklyAvailability{
		Monday: []entities.TimeRange{{Start: "09:00", End: "17:00"}},
	}
	assert.True(t, service.hasAvailability(withMonday))

	// Has Sunday availability
	withSunday := entities.WeeklyAvailability{
		Sunday: []entities.TimeRange{{Start: "10:00", End: "14:00"}},
	}
	assert.True(t, service.hasAvailability(withSunday))
}

func TestGetDefaultAllDayAvailability(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	result := service.getDefaultAllDayAvailability()

	// All days should have 00:00-23:59
	days := [][]entities.TimeRange{
		result.Monday, result.Tuesday, result.Wednesday,
		result.Thursday, result.Friday, result.Saturday, result.Sunday,
	}

	for _, day := range days {
		assert.Equal(t, 1, len(day))
		assert.Equal(t, "00:00", day[0].Start)
		assert.Equal(t, "23:59", day[0].End)
	}
}

func TestCalculateFreeSlots_UsesCalendarFallback(t *testing.T) {
	db := setupFreeSlotsTestDB(t)
	service := newTestFreeSlotsService(db)

	// Setup calendars table
	err := db.Exec(`
		CREATE TABLE calendars (
			id INTEGER PRIMARY KEY,
			tenant_id INTEGER,
			weekly_availability JSON,
			deleted_at DATETIME
		)
	`).Error
	require.NoError(t, err)

	// Calendar with specific availability
	calendarAvailability := entities.WeeklyAvailability{
		Monday: []entities.TimeRange{{Start: "10:00", End: "12:00"}},
	}
	availJSON, _ := calendarAvailability.Value()
	err = db.Exec(`
		INSERT INTO calendars (id, tenant_id, weekly_availability)
		VALUES (?, ?, ?)
	`, 1, 1, availJSON).Error
	require.NoError(t, err)

	// Template with NO availability (should fallback to calendar)
	template := &entities.BookingTemplate{
		SlotDuration:       30,
		BufferTime:         0,
		MinNoticeHours:     0,
		AdvanceBookingDays: 365,
		WeeklyAvailability: entities.WeeklyAvailability{}, // Empty
		AllowedIntervals:   []entities.IntervalType{"none"},
		MaxSeriesBookings:  0,
	}

	startDate := getNextWeekday(time.Monday, 7)
	endDate := startDate.Add(23*time.Hour + 59*time.Minute + 59*time.Second)

	req := FreeSlotsRequest{
		TemplateID: 1,
		TenantID:   1,
		CalendarID: 1,
		StartDate:  startDate,
		EndDate:    endDate,
		Timezone:   "UTC",
	}

	result, err := service.CalculateFreeSlots(req, template)
	require.NoError(t, err)

	// Should have slots only in the 10:00-12:00 window
	assert.Greater(t, len(result.Slots), 0, "Should have generated slots")

	for _, slot := range result.Slots {
		slotTime, _ := time.Parse(time.RFC3339, slot.StartTime)
		hour := slotTime.Hour()
		assert.GreaterOrEqual(t, hour, 10, "Slot should be at or after 10:00")
		assert.Less(t, hour, 12, "Slot should be before 12:00")
	}

	// Config should reflect the calendar availability
	assert.Equal(t, 1, len(result.Config.WeeklyAvailability.Monday))
	assert.Equal(t, "10:00", result.Config.WeeklyAvailability.Monday[0].Start)
}
