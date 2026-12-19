// Package config reads the process environment. No secrets have defaults.
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL    string
	SessionSecret  string
	PreviewSecret  string
	MediaDir       string
	SiteURL        string
	SiteMode       string // demo | public
	SiteIndexable  bool
	AllowedOrigins []string
	TrustProxy     bool
	ListenAddr     string
	MigrateOnStart bool
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func envBool(k string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(k))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Load reads configuration. needSecrets enables the strict checks used by `serve`.
func Load(needSecrets bool) (*Config, error) {
	c := &Config{
		DatabaseURL:    env("DATABASE_URL", ""),
		SessionSecret:  os.Getenv("SESSION_SECRET"),
		PreviewSecret:  os.Getenv("PREVIEW_SECRET"),
		MediaDir:       env("MEDIA_DIR", "./media"),
		SiteURL:        strings.TrimRight(env("SITE_URL", "http://localhost:8080"), "/"),
		SiteMode:       strings.ToLower(env("SITE_MODE", "demo")),
		SiteIndexable:  envBool("SITE_INDEXABLE"),
		TrustProxy:     envBool("TRUST_PROXY"),
		ListenAddr:     env("LISTEN_ADDR", ":8081"),
		MigrateOnStart: envBool("MIGRATE_ON_START"),
	}
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL не задан")
	}
	if c.SiteMode != "demo" && c.SiteMode != "public" {
		return nil, fmt.Errorf("SITE_MODE должен быть demo или public, получено %q", c.SiteMode)
	}
	if needSecrets {
		if len(c.SessionSecret) < 32 {
			return nil, errors.New("SESSION_SECRET должен быть не короче 32 байт")
		}
		if len(c.PreviewSecret) < 16 {
			return nil, errors.New("PREVIEW_SECRET должен быть не короче 16 байт")
		}
	}
	return c, nil
}

// Indexable is always false in demo mode.
func (c *Config) Indexable() bool { return c.SiteMode == "public" && c.SiteIndexable }
