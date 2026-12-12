package config

import (
	"bufio"
	"os"
	"strings"
)

type Config struct{ DatabaseURL, JWTSecret, Port, CORSOrigin string }

func Load() Config {
	// Minimal .env reader; process environment always wins.
	f, err := os.Open(".env")
	if err == nil {
		defer f.Close()
		s := bufio.NewScanner(f)
		for s.Scan() {
			line := strings.TrimSpace(s.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			p := strings.SplitN(line, "=", 2)
			if len(p) == 2 {
				if _, ok := os.LookupEnv(strings.TrimSpace(p[0])); !ok {
					_ = os.Setenv(strings.TrimSpace(p[0]), strings.Trim(strings.TrimSpace(p[1]), `"'`))
				}
			}
		}
	}
	get := func(k, d string) string {
		if v := os.Getenv(k); v != "" {
			return v
		}
		return d
	}
	return Config{get("DATABASE_URL", "postgres://anime:anime_dev@localhost:5432/anime?sslmode=disable"), get("JWT_SECRET", "dev-only-change-me"), get("PORT", "8080"), get("CORS_ORIGIN", "http://localhost:8088")}
}
