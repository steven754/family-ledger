package config

import (
	"testing"
	"time"
)

func TestSecretsAndExpiry(t *testing.T) {
	t.Setenv("DATABASE_DSN", "test")
	t.Setenv("ACCESS_TOKEN_HOURS", "")
	t.Setenv("REFRESH_TOKEN_DAYS", "")
	for _, secret := range []string{"", "short-secret"} {
		t.Setenv("JWT_SECRET", secret)
		if _, e := Load(); e == nil {
			t.Fatal("weak secret accepted")
		}
	}
	t.Setenv("JWT_SECRET", "a-strong-test-secret-32-bytes-long")
	c, e := Load()
	if e != nil || c.AccessTTL != 24*time.Hour || c.RefreshTTL != 30*24*time.Hour {
		t.Fatal(c, e)
	}
	t.Setenv("ACCESS_TOKEN_HOURS", "48")
	t.Setenv("REFRESH_TOKEN_DAYS", "60")
	c, e = Load()
	if e != nil || c.AccessTTL != 48*time.Hour || c.RefreshTTL != 60*24*time.Hour {
		t.Fatal(c, e)
	}
	t.Setenv("ACCESS_TOKEN_HOURS", "0")
	if _, e = Load(); e == nil {
		t.Fatal("invalid expiry accepted")
	}
}
