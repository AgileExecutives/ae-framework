// Package database provides reusable database connection utilities for ae-base-server applications.
//
// This package contains the core database connection logic that can be used by any application
// built on ae-base-server. It provides configuration management, connection pooling, and
// database creation utilities.
//
// For seeding operations, see the internal/database package which contains base-server
// specific seeding logic.
package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/AgileExecutives/ae-framework/serverbase/pkg/core"
	"gorm.io/driver/postgres"
	"gorm.io/driver/sqlite"
)

type gormLogAdapter struct {
	enabled bool
	level   string
	logger  core.Logger
}

func (a gormLogAdapter) LogMode(logger.LogLevel) logger.Interface { return a }
func (a gormLogAdapter) Info(_ context.Context, msg string, args ...interface{}) {
	if a.enabled && (a.level == "debug" || a.level == "info") {
		a.logger.With("category", "sql").Info(fmt.Sprintf(msg, args...))
	}
}
func (a gormLogAdapter) Warn(_ context.Context, msg string, args ...interface{}) {
	if a.enabled {
		a.logger.With("category", "sql").Warn(fmt.Sprintf(msg, args...))
	}
}
func (a gormLogAdapter) Error(_ context.Context, msg string, args ...interface{}) {
	a.logger.With("category", "sql").Error(fmt.Sprintf(msg, args...))
}
func (a gormLogAdapter) Trace(_ context.Context, _ time.Time, fc func() (string, int64), err error) {
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return
		}
		a.logger.With("category", "sql").Error("SQL error:", err)
		return
	}
	if !a.enabled || a.level == "error" {
		return
	}
	sql, _ := fc()
	a.logger.With("category", "sql").Debug(sql)
}

// Config holds database configuration
type Config struct {
	Host     string
	Port     string
	User     string
	Password string
	DBName   string
	SSLMode  string
	LogLevel string
	LogSQL   bool
}

// CreateDatabaseIfNotExists creates the database if it doesn't exist
func CreateDatabaseIfNotExists(config Config, loggers ...core.Logger) error {
	appLogger := core.NewLogger()
	if len(loggers) > 0 && loggers[0] != nil {
		appLogger = loggers[0]
	}
	// Connect to PostgreSQL without specifying database (connect to 'postgres' database)
	adminDSN := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=postgres sslmode=%s",
		config.Host, config.Port, config.User, config.Password, config.SSLMode)
	appLogger.With("category", "sql").Info("Connecting to PostgreSQL server:", connectionLogString(config, "postgres"))

	adminDB, err := gorm.Open(postgres.Open(adminDSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent), // Silent for admin operations
	})
	if err != nil {
		return fmt.Errorf("failed to connect to PostgreSQL server: %w", err)
	}

	// Get the underlying SQL database
	sqlDB, err := adminDB.DB()
	if err != nil {
		return fmt.Errorf("failed to get underlying database: %w", err)
	}
	defer sqlDB.Close()

	// Check if database exists
	var exists bool
	query := `SELECT EXISTS(SELECT datname FROM pg_catalog.pg_database WHERE datname = $1)`
	err = adminDB.Raw(query, config.DBName).Scan(&exists).Error
	if err != nil {
		return fmt.Errorf("failed to check if database exists: %w", err)
	}

	if !exists {
		appLogger.With("category", "sql").Info("Creating database:", config.DBName)
		createQuery := fmt.Sprintf("CREATE DATABASE %s", config.DBName)
		err = adminDB.Exec(createQuery).Error
		if err != nil {
			return fmt.Errorf("failed to create database '%s': %w", config.DBName, err)
		}
		appLogger.With("category", "sql").Info("Database created successfully:", config.DBName)
	} else {
		appLogger.With("category", "sql").Info("Database already exists:", config.DBName)
	}

	return nil
}

// Connect creates a database connection
func Connect(config Config, loggers ...core.Logger) (*gorm.DB, error) {
	dsn := fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s TimeZone=UTC",
		config.Host, config.Port, config.User, config.Password, config.DBName, config.SSLMode)
	appLogger := core.NewLogger()
	if len(loggers) > 0 && loggers[0] != nil {
		appLogger = loggers[0]
	}
	appLogger.With("category", "sql").Info("Connecting to database:", connectionLogString(config, config.DBName))
	gormLogger := gormLogAdapter{enabled: config.LogSQL, level: config.LogLevel, logger: appLogger}
	db, err := gorm.Open(postgres.New(postgres.Config{
		DSN:                  dsn,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger:                                   gormLogger,
		DisableForeignKeyConstraintWhenMigrating: true,
		PrepareStmt:                              false,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to database: %w", err)
	}

	// Configure the connection pool
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("failed to get underlying sql.DB: %w", err)
	}

	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(100)

	return db, nil
}

// ConnectWithAutoCreate creates the database if it doesn't exist, then connects to it
func ConnectWithAutoCreate(config Config, loggers ...core.Logger) (*gorm.DB, error) {
	// If requested, use an in-memory SQLite database for local testing
	if os.Getenv("USE_IN_MEMORY_DB") == "true" {
		// Allow overriding the in-memory DSN via env var for reproducible tests.
		// Default to a shared in-memory database so multiple connections in the
		// same process see the same schema: file:ae_saas?mode=memory&cache=shared
		dsn := os.Getenv("IN_MEMORY_DB_DSN")
		if dsn == "" {
			dsn = "file:ae_saas?mode=memory&cache=shared"
		}
		appLogger := core.NewLogger()
		if len(loggers) > 0 && loggers[0] != nil {
			appLogger = loggers[0]
		}
		appLogger.With("category", "sql").Info("Connecting to in-memory SQLite database:", dsn)
		gormLogger := gormLogAdapter{enabled: config.LogSQL, level: config.LogLevel, logger: appLogger}
		db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
			Logger:                                   gormLogger,
			DisableForeignKeyConstraintWhenMigrating: true,
			PrepareStmt:                              false,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to open in-memory sqlite DB (%s): %w", dsn, err)
		}

		// Enable WAL journal mode to reduce locking contention during concurrent
		// reads/writes. This helps the in-memory shared-cache SQLite instance used
		// by the test harness avoid "database is locked" errors.
		if execErr := db.Exec("PRAGMA journal_mode = WAL;").Error; execErr != nil {
			appLogger.With("category", "sql").Warn("failed to set sqlite PRAGMA journal_mode=WAL:", execErr)
		} else {
			appLogger.With("category", "sql").Debug("sqlite: set PRAGMA journal_mode=WAL on", dsn)
		}
		return db, nil
	}

	// First, ensure the database exists
	if err := CreateDatabaseIfNotExists(config, loggers...); err != nil {
		return nil, err
	}

	// Then connect to the database
	return Connect(config, loggers...)
}

// GetDefaultConfig returns default database configuration
func GetDefaultConfig() Config {
	return Config{
		Host:     "localhost",
		Port:     "5432",
		User:     "postgres",
		Password: "password",
		DBName:   "ae_saas_basic",
		SSLMode:  "disable",
	}
}

func connectionLogString(config Config, dbName string) string {
	return fmt.Sprintf("host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		config.Host, config.Port, config.User, maskPassword(config.Password), dbName, config.SSLMode)
}

func maskPassword(password string) string {
	if password == "" {
		return "<empty>"
	}
	return "********"
}
