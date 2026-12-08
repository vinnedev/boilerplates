package repositories

import (
	"github.com/jackc/pgx/v5/pgxpool"

	items_rep "github.com/vinnedev/boilerplates/go/http/domain/repositories/items"
	ping_rep "github.com/vinnedev/boilerplates/go/http/domain/repositories/ping"
)

type Container struct {
	Items items_rep.ItemRepository
	Ping  ping_rep.PingRepository
}

type Options struct {
	Writer *pgxpool.Pool
	Reader *pgxpool.Pool
}

func New(opts Options) *Container {
	return &Container{
		Items: items_rep.NewRepository(opts.Writer, opts.Reader),
		Ping:  ping_rep.NewRepository(opts.Writer, opts.Reader),
	}
}
