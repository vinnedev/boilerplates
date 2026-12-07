package repositories

import (
	items_rep "example.com/microservice/domain/repositories/items"
	ping_rep "example.com/microservice/domain/repositories/ping"

	"github.com/jmoiron/sqlx"
)

type Container struct {
	Items items_rep.ItemRepository
	Ping  ping_rep.PingRepository
}

type Options struct {
	WriterSqlx *sqlx.DB
	ReaderSqlx *sqlx.DB
}

func New(options Options) *Container {
	return &Container{
		Items: items_rep.NewSqlxRepository(options.WriterSqlx, options.ReaderSqlx),
		Ping:  ping_rep.NewSqlxRepository(options.WriterSqlx, options.ReaderSqlx),
	}
}
