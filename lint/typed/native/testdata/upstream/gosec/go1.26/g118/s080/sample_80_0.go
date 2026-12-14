package main

import (
	"context"
	"database/sql"
)

func execInLoop(ctx context.Context, db *sql.DB) {
	for {
		db.Exec("UPDATE users SET active = 1") //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard"), diag("G104: Errors unhandled")
	}
}
