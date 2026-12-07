package lib

import (
	"fmt"
	"sync"
	"time"

	"example.com/microservice/config"
	"example.com/microservice/domain/repositories"
	"github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

const (
	databaseConnectTimeout = 5 * time.Second
	databaseReadTimeout    = 5 * time.Second
	databaseWriteTimeout   = 5 * time.Second
	databaseMaxOpenConns   = 10
	databaseMaxIdleConns   = 2
	databaseMaxLifetime    = 5 * time.Minute
	databaseMaxIdleTime    = time.Minute
)

var databaseStore struct {
	sync.Mutex
	database     *sqlx.DB
	repositories *repositories.Container
}

func UseSqlx() (*repositories.Container, error) {
	databaseStore.Lock()
	defer databaseStore.Unlock()

	if databaseStore.repositories != nil {
		return databaseStore.repositories, nil
	}

	database, err := openDatabase()
	if err != nil {
		return nil, err
	}

	databaseStore.database = database
	databaseStore.repositories = repositories.New(repositories.Options{
		ReaderSqlx: database,
		WriterSqlx: database,
	})

	return databaseStore.repositories, nil
}

func Close() error {
	databaseStore.Lock()
	database := databaseStore.database
	databaseStore.database = nil
	databaseStore.repositories = nil
	databaseStore.Unlock()

	if database == nil {
		return nil
	}

	return database.Close()
}

func openDatabase() (*sqlx.DB, error) {
	connectionString, err := config.MySQLConnectionString()
	if err != nil {
		return nil, err
	}

	dsn, err := mysql.ParseDSN(connectionString)
	if err != nil {
		return nil, fmt.Errorf("parse MYSQL_CONNECTION_STRING: %w", err)
	}

	if dsn.Net != "tcp" {
		return nil, fmt.Errorf("MYSQL_CONNECTION_STRING must use tcp")
	}

	dsn.Timeout = databaseConnectTimeout
	dsn.ReadTimeout = databaseReadTimeout
	dsn.WriteTimeout = databaseWriteTimeout
	dsn.ParseTime = true

	database, err := sqlx.Open("mysql", dsn.FormatDSN())
	if err != nil {
		return nil, fmt.Errorf("open MySQL pool: %w", err)
	}

	configurePool(database)

	return database, nil
}

func configurePool(database *sqlx.DB) {
	database.SetMaxOpenConns(databaseMaxOpenConns)
	database.SetMaxIdleConns(databaseMaxIdleConns)
	database.SetConnMaxLifetime(databaseMaxLifetime)
	database.SetConnMaxIdleTime(databaseMaxIdleTime)
}
