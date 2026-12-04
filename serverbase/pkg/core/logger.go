package core

import (
	"fmt"
	"log"
	"os"
	"strings"
)

// simpleLogger implements Logger interface using standard library
type simpleLogger struct {
	logger *log.Logger
	fields map[string]interface{}
	level  string
	sql    bool
	http   bool
	event  bool
}

// LogSettings controls log levels and optional diagnostic categories.
type LogSettings struct {
	Level    string
	SQL      bool
	HTTP     bool
	EventBus bool
}

// NewLogger creates a new logger
func NewLogger() Logger {
	return NewLoggerWithSettings(LogSettings{Level: "info", SQL: false, HTTP: false, EventBus: true})
}

// NewLoggerWithSettings creates a logger with level and category filtering.
func NewLoggerWithSettings(settings LogSettings) Logger {
	return &simpleLogger{
		logger: log.New(os.Stdout, "", log.LstdFlags|log.Lshortfile),
		fields: make(map[string]interface{}),
		level:  normalizeLogLevel(settings.Level),
		sql:    settings.SQL,
		http:   settings.HTTP,
		event:  settings.EventBus,
	}
}

// Debug logs debug messages
func (l *simpleLogger) Debug(args ...interface{}) {
	if l.levelAllows("debug") {
		l.logWithLevel("DEBUG", args...)
	}
}

// Info logs info messages
func (l *simpleLogger) Info(args ...interface{}) {
	if l.levelAllows("info") {
		l.logWithLevel("INFO", args...)
	}
}

// Warn logs warning messages
func (l *simpleLogger) Warn(args ...interface{}) {
	if l.levelAllows("warn") {
		l.logWithLevel("WARN", args...)
	}
}

// Error logs error messages
func (l *simpleLogger) Error(args ...interface{}) {
	l.logWithLevel("ERROR", args...)
}

// Fatal logs fatal messages and exits
func (l *simpleLogger) Fatal(args ...interface{}) {
	l.logWithLevel("FATAL", args...)
	os.Exit(1)
}

// With creates a new logger with additional fields
func (l *simpleLogger) With(key string, value interface{}) Logger {
	newFields := make(map[string]interface{})
	for k, v := range l.fields {
		newFields[k] = v
	}
	newFields[key] = value

	return &simpleLogger{
		logger: l.logger,
		fields: newFields,
		level:  l.level,
		sql:    l.sql,
		http:   l.http,
		event:  l.event,
	}
}

func normalizeLogLevel(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug", "trace":
		return "debug"
	case "error", "fatal":
		return "error"
	default:
		return "info"
	}
}

func (l *simpleLogger) levelAllows(level string) bool {
	if l.level == "error" {
		return false
	}
	if l.level == "debug" {
		return true
	}
	return level != "debug"
}

func (l *simpleLogger) categoryEnabled() bool {
	category, _ := l.fields["category"].(string)
	switch strings.ToLower(category) {
	case "sql":
		return l.sql
	case "http", "network":
		return l.http
	case "eventbus", "event_bus", "event":
		return l.event
	default:
		return true
	}
}

func formatLogArgs(args ...interface{}) string {
	if len(args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(args))
	for i := 0; i < len(args); i += 2 {
		if i+1 < len(args) {
			key, ok := args[i].(string)
			if ok {
				parts = append(parts, fmt.Sprintf("%s=%v", key, args[i+1]))
				continue
			}
		}
		parts = append(parts, fmt.Sprint(args[i]))
		if i+1 < len(args) {
			parts = append(parts, fmt.Sprint(args[i+1]))
		}
	}
	return strings.Join(parts, " ")
}

// logWithLevel logs with a specific level
func (l *simpleLogger) logWithLevel(level string, args ...interface{}) {
	if level != "ERROR" && level != "FATAL" && !l.categoryEnabled() {
		return
	}
	message := formatLogArgs(args...)

	if len(l.fields) > 0 {
		fieldsStr := ""
		for k, v := range l.fields {
			fieldsStr += fmt.Sprintf(" %s=%v", k, v)
		}
		message = fmt.Sprintf("[%s]%s %s", level, fieldsStr, message)
	} else {
		message = fmt.Sprintf("[%s] %s", level, message)
	}

	l.logger.Println(message)
}
