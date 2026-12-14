package main

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type config struct {
	address, databaseURL string
	compatibility        bool
	secret               []byte
	tokenTTL, holdTTL    time.Duration
	opening              time.Time
	origins              map[string]bool
}

func setting(name, fallback string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return fallback
}

func readConfig() (config, error) {
	var cfg config
	mode := setting("APP_ENV", "development")
	if mode != "development" && mode != "production" {
		return cfg, fmt.Errorf("APP_ENV must be development or production")
	}
	port, err := strconv.Atoi(setting("PORT", "8080"))
	if err != nil || port < 1 || port > 65535 {
		return cfg, fmt.Errorf("PORT must be an integer between 1 and 65535")
	}
	cfg.compatibility, err = strconv.ParseBool(setting("LOCAL_COMPATIBILITY", "false"))
	if err != nil {
		return cfg, fmt.Errorf("LOCAL_COMPATIBILITY must be true or false")
	}
	cfg.databaseURL = os.Getenv("DATABASE_URL")
	if mode == "production" && (cfg.databaseURL == "" || cfg.compatibility) {
		return cfg, fmt.Errorf("production requires DATABASE_URL and disables LOCAL_COMPATIBILITY")
	}
	cfg.address = fmt.Sprintf(":%d", port)
	if cfg.compatibility {
		cfg.address = "127.0.0.1" + cfg.address
	}
	if cfg.databaseURL != "" {
		parsed, err := url.Parse(cfg.databaseURL)
		if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") ||
			parsed.Hostname() == "" || len(parsed.Path) < 2 || parsed.Fragment != "" {
			return cfg, fmt.Errorf("DATABASE_URL must be a PostgreSQL URL including a host and database")
		}
	}

	if secret := os.Getenv("AUTH_SECRET"); secret != "" {
		cfg.secret, err = base64.StdEncoding.Strict().DecodeString(secret)
		if err != nil || len(cfg.secret) < 32 {
			return cfg, fmt.Errorf("AUTH_SECRET must be standard base64 encoding at least 32 random bytes")
		}
	} else if cfg.databaseURL != "" {
		return cfg, fmt.Errorf("AUTH_SECRET is required with DATABASE_URL")
	}
	if cfg.databaseURL == "" {
		// memory identities disappear on restart, so their tokens must expire with the process
		cfg.secret = make([]byte, 32)
		rand.Read(cfg.secret)
	}
	cfg.tokenTTL, err = durationSetting("AUTH_TOKEN_TTL", "1h", time.Minute, 24*time.Hour)
	if err != nil {
		return cfg, err
	}
	cfg.holdTTL, err = durationSetting("HOLD_DURATION", "5m", time.Second, 30*time.Minute)
	if err != nil {
		return cfg, err
	}
	opening := setting("TATKAL_OPEN_TIME", "10:00")
	cfg.opening, err = time.Parse("15:04", opening)
	if err != nil || cfg.opening.Format("15:04") != opening {
		return cfg, fmt.Errorf("TATKAL_OPEN_TIME must be HH:MM in Asia/Kolkata")
	}

	cfg.origins = make(map[string]bool)
	if origins := os.Getenv("CORS_ORIGINS"); origins != "" {
		for _, origin := range strings.Split(origins, ",") {
			origin = strings.TrimSpace(origin)
			u, err := url.Parse(origin)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
				u.Hostname() == "" || u.User != nil || u.Path != "" || u.ForceQuery || u.RawQuery != "" ||
				u.Fragment != "" || strings.ContainsAny(origin, "*#") {
				return cfg, fmt.Errorf("CORS_ORIGINS must contain exact HTTP origins without paths")
			}
			cfg.origins[origin] = true
		}
	}
	return cfg, nil
}

func durationSetting(name, fallback string, min, max time.Duration) (time.Duration, error) {
	value, err := time.ParseDuration(setting(name, fallback))
	if err != nil || value < min || value > max {
		return 0, fmt.Errorf("%s must be a duration between %s and %s", name, min, max)
	}
	return value, nil
}
