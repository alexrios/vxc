package main

import (
	"context"
	"database/sql"
)

type Querier interface {
	QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error)
}

func queryLoop(ctx context.Context, q Querier) {
	for {
		q.QueryContext(ctx, "SELECT 1") //@ diag("G118: Long-running loop performs calls without a ctx.Done() cancellation guard"), diag("G104: Errors unhandled")
	}
}
