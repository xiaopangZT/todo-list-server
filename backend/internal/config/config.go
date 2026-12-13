// Package config loads all application settings from environment variables.
package config

import (
	"fmt"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr string

	DBHost     string
	DBPort     string
	DBName     string
	DBUser     string
	DBPassword string

	// DBConnectTimeout bounds how long startup keeps retrying the database.
	DBConnectTimeout  time.Duration
	DBConnectInterval time.Duration

	// CookieSecure controls the Secure attribute of session cookies.
	CookieSecure bool
}

// Load reads configuration through lookup (os.LookupEnv in production).
func Load(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, def string) string {
		if v, ok := lookup(key); ok && v != "" {
			return v
		}
		return def
	}
	c := Config{
		HTTPAddr:          get("APP_HTTP_ADDR", ":8080"),
		DBHost:            get("DB_HOST", "db"),
		DBPort:            get("DB_PORT", "3306"),
		DBName:            get("DB_NAME", ""),
		DBUser:            get("DB_USER", ""),
		DBPassword:        get("DB_PASSWORD", ""),
		DBConnectTimeout:  60 * time.Second,
		DBConnectInterval: time.Second,
	}

	var errs []string
	for key, val := range map[string]string{
		"DB_NAME": c.DBName, "DB_USER": c.DBUser, "DB_PASSWORD": c.DBPassword,
	} {
		if val == "" {
			errs = append(errs, key)
		}
	}
	if len(errs) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %v", errs)
	}

	if v := get("COOKIE_SECURE", "false"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("COOKIE_SECURE: %w", err)
		}
		c.CookieSecure = b
	}
	if v := get("DB_CONNECT_TIMEOUT", ""); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("DB_CONNECT_TIMEOUT: %w", err)
		}
		c.DBConnectTimeout = d
	}
	return c, nil
}
