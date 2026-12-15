package handlers

import (
	"testing"

	"github.com/AgileExecutives/ae-framework/serverbase/pkg/testutils"
	"github.com/AgileExecutives/ae-framework/shared-modules/calendar/entities"
	"github.com/AgileExecutives/ae-framework/shared-modules/calendar/services"
)

func TestCalendarEventHandlerCreatesDefaultCalendar(t *testing.T) {
	db := testutils.SetupTestDB(t)
	if err := db.AutoMigrate(&entities.Calendar{}); err != nil {
		t.Fatalf("migrate calendar: %v", err)
	}

	handler := NewCalendarEventHandler(services.NewCalendarService(db))
	if handler.EventType() != "user.created" {
		t.Fatalf("unexpected event type: %s", handler.EventType())
	}

	event := map[string]interface{}{
		"user_id":   "7",
		"email":     "user@example.com",
		"tenant_id": "42",
	}
	if err := handler.Handle(event); err != nil {
		t.Fatalf("handle user.created: %v", err)
	}

	var calendar entities.Calendar
	if err := db.Where("tenant_id = ? AND user_id = ?", 42, 7).First(&calendar).Error; err != nil {
		t.Fatalf("load created calendar: %v", err)
	}
	if calendar.Title != "My Calendar" {
		t.Fatalf("unexpected calendar title: %q", calendar.Title)
	}
	if calendar.Color != "#4285F4" {
		t.Fatalf("unexpected calendar color: %q", calendar.Color)
	}
	if calendar.Timezone != "Europe/Berlin" {
		t.Fatalf("unexpected timezone: %q", calendar.Timezone)
	}
}

func TestCalendarEventHandlerIsIdempotent(t *testing.T) {
	db := testutils.SetupTestDB(t)
	if err := db.AutoMigrate(&entities.Calendar{}); err != nil {
		t.Fatalf("migrate calendar: %v", err)
	}

	handler := NewCalendarEventHandler(services.NewCalendarService(db))
	event := map[string]interface{}{
		"user_id":   float64(7),
		"email":     "user@example.com",
		"tenant_id": float64(42),
	}
	if err := handler.Handle(event); err != nil {
		t.Fatalf("first handle: %v", err)
	}
	if err := handler.Handle(event); err != nil {
		t.Fatalf("second handle: %v", err)
	}

	var count int64
	if err := db.Model(&entities.Calendar{}).Where("tenant_id = ? AND user_id = ?", 42, 7).Count(&count).Error; err != nil {
		t.Fatalf("count calendars: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected one default calendar, got %d", count)
	}
}
