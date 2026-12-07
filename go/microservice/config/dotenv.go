package config

import (
	"os"
	"strings"
	"sync"

	"github.com/joho/godotenv"
)

var loadEnvironmentOnce sync.Once

func GetEnv(key, fallback string) string {
	loadEnvironmentOnce.Do(func() {
		_ = godotenv.Load()
	})

	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}
