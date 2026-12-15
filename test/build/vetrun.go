package build

import (
	"context"
	"errors"
)

type vetRun struct {
	done chan struct{}
	got  vetx
	out  []byte
	err  error
	lost bool
}

func (v *vetter) shared(ctx context.Context, id string, vet func() (vetx, []byte, error)) (vetx, []byte, error) {
	for {
		v.mu.Lock()
		r, taken := v.runs[id]
		if !taken {
			r = &vetRun{done: make(chan struct{}), err: errors.New("vet panicked")}
			if v.runs == nil {
				v.runs = map[string]*vetRun{}
			}
			v.runs[id] = r
		}
		v.mu.Unlock()
		if !taken {
			return v.lead(ctx, id, r, vet)
		}
		select {
		case <-r.done:
		case <-ctx.Done():
			return vetx{}, nil, ctx.Err()
		}
		if !r.lost {
			return r.got, r.out, r.err
		}
	}
}

func (v *vetter) lead(ctx context.Context, id string, r *vetRun, vet func() (vetx, []byte, error)) (vetx, []byte, error) {
	defer func() {
		r.lost = r.err != nil && ctx.Err() != nil
		if _, reported := errors.AsType[*VetError](r.err); !reported || r.lost {
			v.mu.Lock()
			delete(v.runs, id)
			v.mu.Unlock()
		}
		close(r.done)
	}()
	r.got, r.out, r.err = vet()
	return r.got, r.out, r.err
}
