package serverbase

import "os"

// Config contains minimal server configuration.
type Config struct {
	Port string
}

// LoadConfigFromEnv loads minimal config from environment variables.
// - SERVER_PORT: port to bind (default :8085)
func LoadConfigFromEnv() *Config {
	port := os.Getenv("SERVER_PORT")
	if port == "" {
		port = ":8085"
	}
	return &Config{Port: port}
}
