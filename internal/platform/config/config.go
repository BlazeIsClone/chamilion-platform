// Package config loads process configuration from APP_* environment variables.
package config

import (
	"errors"
	"fmt"
	"time"

	"github.com/kelseyhightower/envconfig"
)

type Config struct {
	Env         string `envconfig:"ENV" default:"development"` // development | test | staging | production
	HTTPAddr    string `envconfig:"HTTP_ADDR" default:":8080"`
	LogLevel    string `envconfig:"LOG_LEVEL" default:"info"`
	BrandFile   string `envconfig:"BRAND_FILE" required:"true"`
	DatabaseURL string `envconfig:"DATABASE_URL" required:"true"` // app_rw

	AuthMode      string `envconfig:"AUTH_MODE" default:"workos"` // workos | dev
	DevAuthSecret string `envconfig:"DEV_AUTH_SECRET"`

	WorkOSClientID string `envconfig:"WORKOS_CLIENT_ID"`
	WorkOSAPIKey   string `envconfig:"WORKOS_API_KEY"`
	WorkOSIssuer   string `envconfig:"WORKOS_ISSUER"` // optional; checked when set

	InviteTTL time.Duration `envconfig:"INVITE_TTL" default:"168h"`
}

func Load() (Config, error) {
	var c Config
	if err := envconfig.Process("APP", &c); err != nil {
		return c, err
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	switch c.AuthMode {
	case "dev":
		if c.Env == "production" || c.Env == "staging" {
			return fmt.Errorf("APP_AUTH_MODE=dev is not allowed when APP_ENV=%s", c.Env)
		}
		if len(c.DevAuthSecret) < 16 {
			return errors.New("APP_DEV_AUTH_SECRET must be at least 16 characters in dev auth mode")
		}
	case "workos":
		if c.WorkOSClientID == "" || c.WorkOSAPIKey == "" {
			return errors.New("APP_WORKOS_CLIENT_ID and APP_WORKOS_API_KEY are required in workos auth mode")
		}
	default:
		return fmt.Errorf("unknown APP_AUTH_MODE %q", c.AuthMode)
	}
	return nil
}
