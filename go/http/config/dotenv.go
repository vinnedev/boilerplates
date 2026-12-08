package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	commentPrefix = "#"
	exportPrefix  = "export "
	quotes        = `"'`
)

var ErrMalformedDotenv = errors.New("expected KEY=VALUE")

func GetEnv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}

	return value
}

func LoadDotenv(path string) error {
	content, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	for index, line := range strings.Split(string(content), "\n") {
		if err := applyDotenvLine(line); err != nil {
			return fmt.Errorf("%s line %d: %w", path, index+1, err)
		}
	}

	return nil
}

func applyDotenvLine(line string) error {
	assignment := strings.TrimPrefix(strings.TrimSpace(line), exportPrefix)
	if assignment == "" || strings.HasPrefix(assignment, commentPrefix) {
		return nil
	}

	key, value, found := strings.Cut(assignment, "=")
	key = strings.TrimSpace(key)

	if !found || key == "" || strings.ContainsAny(key, " \t") {
		return ErrMalformedDotenv
	}

	parsed, err := dotenvValue(value)
	if err != nil {
		return err
	}

	if _, defined := os.LookupEnv(key); defined {
		return nil
	}

	if err := os.Setenv(key, parsed); err != nil {
		return fmt.Errorf("set %s: %w", key, err)
	}

	return nil
}

func dotenvValue(raw string) (string, error) {
	value := strings.TrimSpace(raw)

	if value == "" || !strings.ContainsRune(quotes, rune(value[0])) {
		unquoted, _, _ := strings.Cut(value, " "+commentPrefix)

		return strings.TrimSpace(unquoted), nil
	}

	quoted, rest, closed := strings.Cut(value[1:], value[:1])
	rest = strings.TrimSpace(rest)

	if !closed || (rest != "" && !strings.HasPrefix(rest, commentPrefix)) {
		return "", ErrMalformedDotenv
	}

	return quoted, nil
}
