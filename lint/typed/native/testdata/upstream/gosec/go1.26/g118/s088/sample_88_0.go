package main

import "context"

type State struct {
	done context.CancelFunc
}

func manage(ctx context.Context) {
	s := &State{}
	_, s.done = context.WithCancel(ctx)
	defer s.done()
}
