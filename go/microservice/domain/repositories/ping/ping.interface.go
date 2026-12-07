package ping_rep

import "context"

type PingRepository interface {
	Check(ctx context.Context) error
}
