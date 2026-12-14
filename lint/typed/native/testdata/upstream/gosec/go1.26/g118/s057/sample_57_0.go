package main

import (
	"context"
	"database/sql"
)

func beginLoop(ctx context.Context, db *sql.DB) {
	for {
		db.Begin() //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard"), diag("G104: Errors unhandled")
	}
}
