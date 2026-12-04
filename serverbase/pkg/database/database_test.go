package database

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"gorm.io/gorm"
)

type recordingSQLLogger struct {
	errors []string
}

func (l *recordingSQLLogger) Debug(args ...interface{}) {}
func (l *recordingSQLLogger) Info(args ...interface{})  {}
func (l *recordingSQLLogger) Warn(args ...interface{})  {}
func (l *recordingSQLLogger) Error(args ...interface{}) {
	l.errors = append(l.errors, strings.TrimSpace(formatInterfaceArgs(args...)))
}
func (l *recordingSQLLogger) Fatal(args ...interface{}) {}
func (l *recordingSQLLogger) With(key string, value interface{}) core.Logger {
	return l
}

func formatInterfaceArgs(args ...interface{}) string {
	var out []string
	for _, arg := range args {
		out = append(out, strings.TrimSpace(argString(arg)))
	}
	return strings.Join(out, " ")
}

func argString(value interface{}) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(toString(value)), "\n", " "))
}

func toString(value interface{}) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(stringValue(value))
}

func stringValue(value interface{}) string {
	switch v := value.(type) {
	case string:
		return v
	case error:
		return v.Error()
	default:
		return strings.TrimSpace(strings.ReplaceAll(strings.TrimSpace(
			fmt.Sprintf("%v", v),
		), "\n", " "))
	}
}

func TestConnectionLogStringMasksPassword(t *testing.T) {
	config := Config{
		Host:     "localhost",
		Port:     "5432",
		User:     "postgres",
		Password: "super-secret",
		DBName:   "app_db",
		SSLMode:  "disable",
	}

	logLine := connectionLogString(config, config.DBName)
	if strings.Contains(logLine, config.Password) {
		t.Fatalf("connection log leaked password: %s", logLine)
	}
	if !strings.Contains(logLine, "password=********") {
		t.Fatalf("connection log did not contain masked password: %s", logLine)
	}
}

func TestConnectionLogStringShowsEmptyPasswordExplicitly(t *testing.T) {
	config := Config{Host: "localhost", Port: "5432", User: "postgres", DBName: "app_db", SSLMode: "disable"}

	logLine := connectionLogString(config, config.DBName)
	if !strings.Contains(logLine, "password=<empty>") {
		t.Fatalf("connection log did not show empty password marker: %s", logLine)
	}
}

func TestGormTraceSuppressesRecordNotFound(t *testing.T) {
	recorder := &recordingSQLLogger{}
	adapter := gormLogAdapter{enabled: true, level: "debug", logger: recorder}
	adapter.Trace(context.Background(), time.Now(), func() (string, int64) {
		return "SELECT 1", 1
	}, gorm.ErrRecordNotFound)
	if len(recorder.errors) != 0 {
		t.Fatalf("record not found must not be logged as SQL error: %v", recorder.errors)
	}
}
