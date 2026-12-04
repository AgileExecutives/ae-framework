package core

import (
	"testing"
)

func TestLoggerCategoryAndLevelFiltering(t *testing.T) {
	logger := NewLoggerWithSettings(LogSettings{
		Level:    "error",
		SQL:      false,
		HTTP:     false,
		EventBus: false,
	})

	logger.With("category", "eventbus").Info("must be suppressed")
	logger.With("category", "eventbus").Error("errors always pass")

	l := logger.(*simpleLogger)
	if l.levelAllows("debug") {
		t.Fatal("debug logging must be suppressed in error mode")
	}
	eventLogger := l.With("category", "eventbus").(*simpleLogger)
	if eventLogger.categoryEnabled() {
		t.Fatal("eventbus logging must be disabled")
	}
}

func TestFormatLogArgs(t *testing.T) {
	got := formatLogArgs("event_type", "tenant.created", "priority", 100)
	want := "event_type=tenant.created priority=100"
	if got != want {
		t.Fatalf("unexpected formatted args: got %q want %q", got, want)
	}
}
