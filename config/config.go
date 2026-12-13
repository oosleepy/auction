// Package config returns a config struct with redisurl and posgresurl attributes
package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	RedisURL    string
	PostgresURL string
	JWTKey      string
	Addr        string
}

func Loadconfig() Config {
	cfg := Config{
		RedisURL:    os.Getenv("REDIS_URL"),
		PostgresURL: os.Getenv("POSTGRES_URL"),
		JWTKey:      os.Getenv("JWT_KEY"),
		Addr:        os.Getenv("ADDR"),
	}
	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}
	return cfg
}

func (cfg Config) Validate() error {
	missing := make([]string, 0)
	for name, value := range map[string]string{"REDIS_URL": cfg.RedisURL, "POSTGRES_URL": cfg.PostgresURL, "JWT_KEY": cfg.JWTKey} {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}
	if len(cfg.JWTKey) < 32 || strings.Contains(strings.ToLower(cfg.JWTKey), "your-secret") || strings.Contains(strings.ToLower(cfg.JWTKey), "replace-with") {
		return fmt.Errorf("JWT_KEY must be at least 32 characters and must not be a placeholder")
	}
	return nil
}
