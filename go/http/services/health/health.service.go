package health

import (
	"context"
	"fmt"
	"time"

	"github.com/vinnedev/boilerplates/go/http/lib"
)

const checkTimeout = 3 * time.Second

func Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()

	repositories, err := lib.Repositories()
	if err != nil {
		return fmt.Errorf("check health: %w", err)
	}

	if err := repositories.Ping.Check(ctx); err != nil {
		return fmt.Errorf("check health: %w", err)
	}

	return nil
}
