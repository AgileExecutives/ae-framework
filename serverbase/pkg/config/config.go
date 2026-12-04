package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/AgileExecutives/ae-framework/serverbase/pkg/database"
)

// ValidationError represents a configuration validation error
type ValidationError struct {
	Field   string
	Message string
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// ValidationErrors represents multiple validation errors
type ValidationErrors []ValidationError

func (e ValidationErrors) Error() string {
	var messages []string
	for _, err := range e {
		messages = append(messages, err.Error())
	}
	return strings.Join(messages, "; ")
}

// ValidationMode represents the strictness of validation
type ValidationMode string

const (
	ValidationModeDevelopment ValidationMode = "development"
	ValidationModeProduction  ValidationMode = "production"
)

// Config holds all configuration for the application
type Config struct {
	Server    ServerConfig
	Database  database.Config
	JWT       JWTConfig
	Email     EmailConfig
	PDF       PDFConfig
	RateLimit RateLimitConfig
	Swagger   SwaggerConfig
	Logging   LoggingConfig
}

// LoggingConfig controls application diagnostic log categories.
type LoggingConfig struct {
	Level    string
	SQL      bool
	HTTP     bool
	EventBus bool
}

// ServerConfig holds server configuration
type ServerConfig struct {
	Port         string
	Host         string
	Mode         string // gin mode: debug, release, test
	SingleTenant bool   // when true, every request is scoped to tenant ID 1
}

// JWTConfig holds JWT configuration
type JWTConfig struct {
	Secret     string
	ExpiryHour int
}

// EmailConfig holds email configuration
type EmailConfig struct {
	SMTPHost                 string
	SMTPPort                 int
	SMTPUser                 string
	SMTPPassword             string
	FromEmail                string
	FromName                 string
	MockEmail                bool
	RequireEmailVerification bool
}

// PDFConfig holds PDF generation configuration
type PDFConfig struct {
	TemplateDir  string
	OutputDir    string
	PageSize     string
	Orientation  string
	MarginTop    string
	MarginRight  string
	MarginBottom string
	MarginLeft   string
	Quality      int
	EnableJS     bool
	LoadTimeout  int
	MaxFileSize  int64 // Maximum PDF file size in bytes
}

// RateLimitConfig holds rate limiting configuration
type RateLimitConfig struct {
	Enabled bool
}

// SwaggerConfig controls the combined swagger spec served at /swagger/index.html.
type SwaggerConfig struct {
	Title       string
	Description string
	Version     string
}

// Load loads configuration from environment variables with defaults
func Load() Config {
	return Config{
		Server: ServerConfig{
			Port:         getEnv("PORT", "8080"),
			Host:         getEnv("HOST", "0.0.0.0"),
			Mode:         getEnv("GIN_MODE", "debug"),
			SingleTenant: getEnvAsBool("SINGLE_TENANT", false),
		},
		Database: database.Config{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", "postgres"),
			Password: getEnv("DB_PASSWORD", "password"),
			DBName:   getEnv("DB_NAME", "ae_saas_basic"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
			LogLevel: getEnv("LOG_LEVEL", "info"),
			LogSQL:   getEnvAsBool("LOG_SQL", false),
		},
		JWT: JWTConfig{
			Secret:     getEnv("JWT_SECRET", "your-super-secret-jwt-key-change-in-production"),
			ExpiryHour: getEnvAsInt("JWT_EXPIRY_HOUR", 24),
		},
		Email: EmailConfig{
			SMTPHost:                 getEnv("SMTP_HOST", "localhost"),
			SMTPPort:                 getEnvAsInt("SMTP_PORT", 587),
			SMTPUser:                 getEnv("SMTP_USER", ""),
			SMTPPassword:             getEnv("SMTP_PASSWORD", ""),
			FromEmail:                getEnv("FROM_EMAIL", "noreply@ae-saas-basic.com"),
			FromName:                 getEnv("FROM_NAME", "AE SaaS Basic"),
			MockEmail:                getEnvAsBool("MOCK_EMAIL", false),
			RequireEmailVerification: getEnvAsBool("FEATURE_EMAIL_VERIFICATION", true),
		},
		PDF: PDFConfig{
			TemplateDir:  getEnv("PDF_TEMPLATE_DIR", "./statics/templates/pdf"),
			OutputDir:    getEnv("PDF_OUTPUT_DIR", "./output/pdf"),
			PageSize:     getEnv("PDF_PAGE_SIZE", "A4"),
			Orientation:  getEnv("PDF_ORIENTATION", "Portrait"),
			MarginTop:    getEnv("PDF_MARGIN_TOP", "1cm"),
			MarginRight:  getEnv("PDF_MARGIN_RIGHT", "1cm"),
			MarginBottom: getEnv("PDF_MARGIN_BOTTOM", "1cm"),
			MarginLeft:   getEnv("PDF_MARGIN_LEFT", "1cm"),
			Quality:      getEnvAsInt("PDF_QUALITY", 80),
			EnableJS:     getEnvAsBool("PDF_ENABLE_JS", true),
			LoadTimeout:  getEnvAsInt("PDF_LOAD_TIMEOUT", 30),
			MaxFileSize:  getEnvAsInt64("PDF_MAX_FILE_SIZE", 50*1024*1024), // 50MB default
		},
		RateLimit: RateLimitConfig{
			Enabled: getEnvAsBool("RATE_LIMIT_ENABLED", true),
		},
		Swagger: SwaggerConfig{
			Title:       getEnv("SWAGGER_TITLE", "AE SaaS API"),
			Description: getEnv("SWAGGER_DESCRIPTION", "Combined API documentation for all registered modules"),
			Version:     getEnv("SWAGGER_VERSION", "1.0.0"),
		},
		Logging: LoggingConfig{
			Level:    getEnv("LOG_LEVEL", "info"),
			SQL:      getEnvAsBool("LOG_SQL", false),
			HTTP:     getEnvAsBool("LOG_HTTP", false),
			EventBus: getEnvAsBool("LOG_EVENTBUS", true),
		},
	}
}

// getEnv gets environment variable with fallback to default value
func getEnv(key, defaultVal string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultVal
}

// getEnvAsInt gets environment variable as integer with fallback to default value
func getEnvAsInt(key string, defaultVal int) int {
	valueStr := getEnv(key, "")
	if value, err := strconv.Atoi(valueStr); err == nil {
		return value
	}
	return defaultVal
}

// getEnvAsBool gets environment variable as boolean with fallback to default value
func getEnvAsBool(key string, defaultVal bool) bool {
	valueStr := getEnv(key, strconv.FormatBool(defaultVal))
	switch strings.ToLower(strings.TrimSpace(valueStr)) {
	case "yes", "y", "on":
		return true
	case "no", "n", "off":
		return false
	}
	if value, err := strconv.ParseBool(valueStr); err == nil {
		return value
	}
	return defaultVal
}

// getEnvAsInt64 gets environment variable as int64 with fallback to default value
func getEnvAsInt64(key string, defaultVal int64) int64 {
	valueStr := getEnv(key, "")
	if value, err := strconv.ParseInt(valueStr, 10, 64); err == nil {
		return value
	}
	return defaultVal
}

// Validate validates the configuration based on the environment mode
func (c Config) Validate() error {
	mode := ValidationModeDevelopment
	if c.Server.Mode == "release" || os.Getenv("GIN_MODE") == "release" {
		mode = ValidationModeProduction
	}

	return c.ValidateWithMode(mode)
}

// ValidateWithMode validates configuration with specific validation mode
func (c Config) ValidateWithMode(mode ValidationMode) error {
	var errors ValidationErrors

	// Validate JWT Secret (critical in production)
	if mode == ValidationModeProduction {
		if c.JWT.Secret == "" || c.JWT.Secret == "your-super-secret-jwt-key-change-in-production" {
			errors = append(errors, ValidationError{
				Field:   "JWT_SECRET",
				Message: "must be set to a secure value in production (not default)",
			})
		}
		if len(c.JWT.Secret) < 32 {
			errors = append(errors, ValidationError{
				Field:   "JWT_SECRET",
				Message: "must be at least 32 characters long for security",
			})
		}
	}

	// Validate Database Configuration
	if c.Database.Host == "" {
		errors = append(errors, ValidationError{
			Field:   "DB_HOST",
			Message: "database host is required",
		})
	}
	if c.Database.User == "" {
		errors = append(errors, ValidationError{
			Field:   "DB_USER",
			Message: "database user is required",
		})
	}
	if c.Database.DBName == "" {
		errors = append(errors, ValidationError{
			Field:   "DB_NAME",
			Message: "database name is required",
		})
	}

	// Validate Database Password (warn in production)
	if mode == ValidationModeProduction && c.Database.Password == "password" {
		errors = append(errors, ValidationError{
			Field:   "DB_PASSWORD",
			Message: "should not use default password in production",
		})
	}

	// Validate Email Configuration (if not mocked)
	if !c.Email.MockEmail && mode == ValidationModeProduction {
		if c.Email.SMTPHost == "" || c.Email.SMTPHost == "localhost" {
			errors = append(errors, ValidationError{
				Field:   "SMTP_HOST",
				Message: "valid SMTP host required when email is not mocked in production",
			})
		}
		if c.Email.FromEmail == "" {
			errors = append(errors, ValidationError{
				Field:   "FROM_EMAIL",
				Message: "from email address is required",
			})
		}
	}

	// Validate Server Configuration
	if c.Server.Port == "" {
		errors = append(errors, ValidationError{
			Field:   "PORT",
			Message: "server port is required",
		})
	}

	if len(errors) > 0 {
		return errors
	}

	return nil
}

// ValidateRequired validates that critical environment variables are set
func ValidateRequired() error {
	var errors ValidationErrors
	mode := ValidationModeDevelopment

	if os.Getenv("GIN_MODE") == "release" {
		mode = ValidationModeProduction
	}

	// Critical variables that must be set in production
	if mode == ValidationModeProduction {
		requiredVars := map[string]string{
			"JWT_SECRET": "JWT secret key for token signing",
			"DB_HOST":    "Database host address",
			"DB_USER":    "Database user",
			"DB_NAME":    "Database name",
		}

		for varName, description := range requiredVars {
			value := os.Getenv(varName)
			if value == "" {
				errors = append(errors, ValidationError{
					Field:   varName,
					Message: fmt.Sprintf("%s must be set in production", description),
				})
			}
		}

		// Check for default/insecure values
		if jwtSecret := os.Getenv("JWT_SECRET"); jwtSecret == "your-super-secret-jwt-key-change-in-production" {
			errors = append(errors, ValidationError{
				Field:   "JWT_SECRET",
				Message: "must not use default value in production",
			})
		}

		if dbPassword := os.Getenv("DB_PASSWORD"); dbPassword == "password" || dbPassword == "" {
			errors = append(errors, ValidationError{
				Field:   "DB_PASSWORD",
				Message: "must be set to a secure value in production",
			})
		}
	}

	if len(errors) > 0 {
		return errors
	}

	return nil
}
