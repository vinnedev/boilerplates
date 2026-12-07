package health

import (
	"context"
	"fmt"
	"time"

	"example.com/microservice/lib"
)

const requestTimeout = 10 * time.Second

func Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	repositories, err := lib.UseSqlx()
	if err != nil {
		return fmt.Errorf("initialize repositories: %w", err)
	}

	if err := repositories.Ping.Check(ctx); err != nil {
		return fmt.Errorf("check database health: %w", err)
	}

	return nil
}
