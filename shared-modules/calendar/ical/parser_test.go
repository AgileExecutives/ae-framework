package ical

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseAllDayAndTimedEvents(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:holiday-1\r\n" +
		"DTSTART;VALUE=DATE:20260501\r\n" +
		"DTEND;VALUE=DATE:20260502\r\n" +
		"SUMMARY:Tag der Arbeit\r\n" +
		"END:VEVENT\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:holiday-2\r\n" +
		"DTSTART:20260514T100000Z\r\n" +
		"DTEND:20260514T110000Z\r\n" +
		"SUMMARY:Feiertag\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n")

	entries, errors := Parse(data)
	require.Len(t, entries, 2)
	assert.Empty(t, errors)
	assert.True(t, entries[0].IsAllDay)
	assert.Equal(t, "holiday-1", entries[0].UID)
	assert.Equal(t, "2026-05-01", entries[0].StartTime.Format("2006-01-02"))
	assert.Equal(t, "2026-05-02", entries[0].EndTime.Format("2006-01-02"))
	assert.False(t, entries[1].IsAllDay)
}

func TestParseMissingUIDAndStart(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nSUMMARY:Invalid\r\nDTSTART:not-a-date\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	entries, errors := Parse(data)
	assert.Empty(t, entries)
	assert.Len(t, errors, 2)
}

func TestParseFoldedSummary(t *testing.T) {
	data := []byte("BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nUID:folded\r\nDTSTART;VALUE=DATE:20260720\r\nSUMMARY:Sommer\r\n ferien\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	entries, errors := Parse(data)
	require.Len(t, entries, 1)
	assert.Empty(t, errors)
	assert.Equal(t, "Sommerferien", entries[0].Title)
}
