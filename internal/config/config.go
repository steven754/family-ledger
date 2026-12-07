package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DSN, Secret, Addr, WebDir string
	AccessTTL, RefreshTTL     time.Duration
	SecureCookie              bool
}

func Load() (Config, error) {
	c := Config{DSN: os.Getenv("DATABASE_DSN"), Secret: os.Getenv("JWT_SECRET"), Addr: env("LISTEN_ADDR", ":8080"), WebDir: env("WEB_DIR", "web/dist"), AccessTTL: 24 * time.Hour, RefreshTTL: 30 * 24 * time.Hour, SecureCookie: os.Getenv("COOKIE_SECURE") == "true"}
	if len(c.Secret) < 16 {
		return c, fmt.Errorf("JWT_SECRET must contain at least 16 bytes")
	}
	if c.DSN == "" {
		return c, fmt.Errorf("DATABASE_DSN is required")
	}
	if raw := os.Getenv("ACCESS_TOKEN_HOURS"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 8760 {
			return c, fmt.Errorf("ACCESS_TOKEN_HOURS must be 1..8760")
		}
		c.AccessTTL = time.Duration(n) * time.Hour
	}
	if raw := os.Getenv("REFRESH_TOKEN_DAYS"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 365 {
			return c, fmt.Errorf("REFRESH_TOKEN_DAYS must be 1..365")
		}
		c.RefreshTTL = time.Duration(n) * 24 * time.Hour
	}
	return c, nil
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
