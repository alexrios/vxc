package main

import (
	"context"
	"database/sql"
	"fmt"
)

type Env struct {
	DB       *sql.DB
	Shutdown func()
}

func withContext(ctx context.Context, env *Env) error {
	db, closeFn, err := initDatabase(ctx)
	if err != nil {
		return fmt.Errorf("creating database: %w", err)
	}

	prev := env.Shutdown
	env.Shutdown = func() {
		prev()
		closeFn()
	}

	env.DB = db
	return nil
}

func initDatabase(ctx context.Context) (*sql.DB, func(), error) {
	ctx, cancelFunc := context.WithCancel(ctx)
	_ = ctx

	db, err := sql.Open("sqlite", "testing")
	if err != nil {
		return nil, cancelFunc, fmt.Errorf("opening database: %%w", err)
	}
	return db, cancelFunc, nil
}
