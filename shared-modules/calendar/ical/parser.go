package ical

import (
	"bufio"
	"fmt"
	"strings"
	"time"

	"github.com/AgileExecutives/ae-framework/shared-modules/calendar/entities"
)

type ParsedEntry struct {
	UID       string
	Title     string
	StartTime time.Time
	EndTime   time.Time
	IsAllDay  bool
	TimeZone  string
	Location  string
}

func Parse(data []byte) ([]ParsedEntry, []string) {
	lines := unfoldLines(string(data))
	var entries []ParsedEntry
	var errors []string
	inEvent := false
	props := map[string]string{}

	flush := func() {
		uid := strings.TrimSpace(props["UID"])
		dtstart, startRaw, startOK := parsePropertyTime(props["DTSTART"], props["DTSTART_PARAMS"])
		if uid == "" {
			errors = append(errors, "VEVENT: missing UID")
		}
		if !startOK {
			errors = append(errors, fmt.Sprintf("VEVENT %q: invalid or missing DTSTART", uid))
		}
		if uid == "" || !startOK {
			return
		}
		isAllDay := strings.Contains(strings.ToUpper(props["DTSTART_PARAMS"]), "VALUE=DATE") ||
			(len(startRaw) == 8)
		endTime := dtstart
		if raw, ok := props["DTEND"]; ok {
			parsedEnd, _, endOK := parsePropertyTime(raw, props["DTEND_PARAMS"])
			if !endOK {
				errors = append(errors, fmt.Sprintf("VEVENT %q: invalid DTEND", uid))
				return
			}
			endTime = parsedEnd
		} else if isAllDay {
			endTime = dtstart.AddDate(0, 0, 1)
		}
		if !endTime.Before(dtstart) && endTime.Equal(dtstart) && isAllDay {
			// A one-day all-day event remains one day.
		}
		title := strings.TrimSpace(props["SUMMARY"])
		if title == "" {
			title = uid
		}
		location := strings.TrimSpace(props["LOCATION"])
		timezone := ""
		for _, param := range strings.Split(props["DTSTART_PARAMS"], ";") {
			if strings.HasPrefix(strings.ToUpper(param), "TZID=") {
				timezone = strings.TrimSpace(param[strings.Index(param, "=")+1:])
				break
			}
		}
		entries = append(entries, ParsedEntry{
			UID: uid, Title: title, StartTime: dtstart, EndTime: endTime,
			IsAllDay: isAllDay, TimeZone: timezone, Location: location,
		})
	}

	for _, line := range lines {
		upper := strings.ToUpper(line)
		if upper == "BEGIN:VEVENT" {
			inEvent = true
			props = map[string]string{}
			continue
		}
		if upper == "END:VEVENT" {
			if inEvent {
				flush()
			}
			inEvent = false
			props = map[string]string{}
			continue
		}
		if !inEvent {
			continue
		}
		name, params, value := splitProperty(line)
		if name == "DTSTART" || name == "DTEND" {
			props[name] = value
			props[name+"_PARAMS"] = params
		} else {
			props[name] = value
		}
	}
	return entries, errors
}

func unfoldLines(raw string) []string {
	scanner := bufio.NewScanner(strings.NewReader(strings.ReplaceAll(raw, "\r\n", "\n")))
	var lines []string
	for scanner.Scan() {
		line := scanner.Text()
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += strings.TrimPrefix(strings.TrimPrefix(line, " "), "\t")
		} else {
			lines = append(lines, line)
		}
	}
	return lines
}

func splitProperty(line string) (name, params, value string) {
	parts := strings.SplitN(line, ":", 2)
	if len(parts) != 2 {
		return strings.ToUpper(line), "", ""
	}
	left := parts[0]
	value = parts[1]
	leftParts := strings.Split(left, ";")
	name = strings.ToUpper(leftParts[0])
	if len(leftParts) > 1 {
		params = strings.Join(leftParts[1:], ";")
	}
	return name, params, value
}

func parsePropertyTime(property, params string) (time.Time, string, bool) {
	property = strings.TrimSpace(property)
	if property == "" {
		return time.Time{}, "", false
	}
	if len(property) == 8 {
		t, err := time.Parse("20060102", property)
		if err != nil {
			return time.Time{}, property, false
		}
		return t.UTC(), property, true
	}
	for _, layout := range []string{
		"20060102T150405Z",
	} {
		t, err := time.Parse(layout, property)
		if err == nil {
			return t.UTC(), property, true
		}
	}
	for _, param := range strings.Split(params, ";") {
		if strings.HasPrefix(strings.ToUpper(param), "TZID=") {
			timezoneName := param[strings.Index(param, "=")+1:]
			location, err := time.LoadLocation(timezoneName)
			if err == nil {
				t, err := time.ParseInLocation("20060102T150405", property, location)
				if err == nil {
					return t.UTC(), property, true
				}
			}
		}
	}
	t, err := time.Parse("20060102T150405", property)
	if err == nil {
		return t.UTC(), property, true
	}
	return time.Time{}, property, false
}

func ToEntities(entries []ParsedEntry) []entities.ICALEntry {
	result := make([]entities.ICALEntry, 0, len(entries))
	for _, entry := range entries {
		result = append(result, entities.ICALEntry{
			UID: entry.UID, Title: entry.Title, StartTime: entry.StartTime,
			EndTime: entry.EndTime, IsAllDay: entry.IsAllDay,
			TimeZone: entry.TimeZone, Location: entry.Location,
		})
	}
	return result
}
