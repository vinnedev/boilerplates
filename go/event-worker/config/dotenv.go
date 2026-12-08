package config

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/joho/godotenv"
)

var ErrInvalidDotenv = errors.New("invalid dotenv syntax")

func LoadDotenv(path string) error {
	err := godotenv.Load(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return fmt.Errorf("load %s: %w", path, pathErr.Err)
	}

	return fmt.Errorf("load %s: %w", path, ErrInvalidDotenv)
}
