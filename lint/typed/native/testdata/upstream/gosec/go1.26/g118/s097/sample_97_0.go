package main

import "context"

var cancel context.CancelFunc

type App struct{}

func init() {
	ctx, c := context.WithCancel(context.Background())
	cancel = c
	_ = ctx
}

func (a *App) Stop() {
	cancel()
}

func main() {
	app := &App{}
	defer app.Stop()
}
