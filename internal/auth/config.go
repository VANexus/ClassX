package auth

import (
	"errors"
	"os"
	"strings"
)

type SecurityConfig struct {
	Env            string
	SecretKey      string
	Admins         map[string]bool
	InviteRequired bool
	CookiePath     string
	CookieSecure   bool
}

// LoadSecurityConfig fails closed outside development when APP_SECRET_KEY or ADMIN_USERNAMES is missing.
func LoadSecurityConfig() (SecurityConfig, error) {
	env := strings.TrimSpace(os.Getenv("APP_ENV"))
	if env == "" {
		env = "production"
	}
	secret := os.Getenv("APP_SECRET_KEY")
	admins := parseAdmins(os.Getenv("ADMIN_USERNAMES"))
	if env != "development" {
		if len(secret) < 32 {
			return SecurityConfig{}, errors.New("APP_SECRET_KEY must be at least 32 characters outside development")
		}
		if len(admins) == 0 {
			return SecurityConfig{}, errors.New("ADMIN_USERNAMES must be configured outside development")
		}
	} else {
		if len(secret) < 16 {
			secret = "socl-x-development-only-key-not-for-prod"
		}
	}
	cookiePath := strings.TrimSpace(os.Getenv("BASE_PATH"))
	if cookiePath == "" {
		cookiePath = "/"
	}
	return SecurityConfig{
		Env:            env,
		SecretKey:      secret,
		Admins:         admins,
		InviteRequired: os.Getenv("INVITE_REQUIRED") == "true",
		CookiePath:     cookiePath,
		CookieSecure:   os.Getenv("COOKIE_SECURE") == "true",
	}, nil
}

func parseAdmins(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, part := range strings.Split(raw, ",") {
		if id := strings.TrimSpace(part); id != "" {
			out[id] = true
		}
	}
	return out
}
