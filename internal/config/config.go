package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Addr                string
	AdminToken          string
	DBPath              string
	SecretKey           string // for encrypting upstream keys at rest
	PricePromptPerM     float64
	PriceCompletionPerM float64
}

func Load() Config {
	cfg := Config{
		Addr:                getenv("KEYGATE_ADDR", ":8080"),
		AdminToken:          getenv("KEYGATE_ADMIN_TOKEN", ""),
		DBPath:              getenv("KEYGATE_DB_PATH", "./data/keygate.db"),
		SecretKey:           getenv("KEYGATE_SECRET_KEY", "dev-secret-change-me-32bytes!!"),
		PricePromptPerM:     getenvFloat("KEYGATE_PRICE_PROMPT_PER_M", 0.14),
		PriceCompletionPerM: getenvFloat("KEYGATE_PRICE_COMPLETION_PER_M", 0.28),
	}
	return cfg
}

func getenv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func getenvFloat(k string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}
