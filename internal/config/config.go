// Package config reads settings from the environment, loading .env first when present.
package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
	"time"
)

type Config struct {
	Addr           string
	DatabaseURL    string
	Token          string
	AllowedOrigins []string
	CacheTTL       time.Duration
}

func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}

func Load() (Config, error) {
	loadEnvFile(".env")
	c := Config{
		Addr:        envOr("ADDR", ":8081"),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")),
		Token:       strings.TrimSpace(os.Getenv("PUBLIC_API_TOKEN")),
	}
	for _, o := range strings.Split(os.Getenv("ALLOWED_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	ttl, err := time.ParseDuration(envOr("CACHE_TTL", "5s"))
	if err != nil {
		return c, fmt.Errorf("CACHE_TTL: %w", err)
	}
	c.CacheTTL = ttl
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("DATABASE_URL is required")
	}
	if len(c.Token) < 16 {
		return c, fmt.Errorf("PUBLIC_API_TOKEN is required and must be at least 16 characters")
	}
	return c, nil
}

func envOr(k, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}
