// Package cacheprog is a GOCACHEPROG server for the go command: build and test outputs in a local kit/cache Dir, the
// files the go command reads, and in an optional remote Store, so a fresh machine reuses another machine's builds.
package cacheprog

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/cache"
)

type request struct {
	ID       int64
	Command  string
	ActionID []byte `json:",omitempty"`
	OutputID []byte `json:",omitempty"`
	BodySize int64  `json:",omitempty"`
}

type response struct {
	ID            int64
	Err           string     `json:",omitempty"`
	KnownCommands []string   `json:",omitempty"`
	Miss          bool       `json:",omitempty"`
	OutputID      []byte     `json:",omitempty"`
	Size          int64      `json:",omitempty"`
	Time          *time.Time `json:",omitempty"`
	DiskPath      string     `json:",omitempty"`
}

type meta struct {
	OutputID []byte    `json:"output_id"`
	Size     int64     `json:"size"`
	Time     time.Time `json:"time"`
}

// Server answers the go command: Local keeps every body as a file, Remote (nil for none) is read on a local miss and
// written behind each put; Now stamps the entries.
type Server struct {
	Local  cache.Dir
	Remote cache.Store
	Now    func() time.Time

	out     *json.Encoder
	outMu   sync.Mutex
	pending sync.WaitGroup
}

func key(kind string, id []byte) cache.Key {
	return cache.Key(sha256.Sum256(append([]byte("gocacheprog-"+kind+":"), id...)))
}

// Serve reads requests from in and writes responses to out until a close request or the end of in; it waits for the
// remote writes it started before it returns.
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	s.out = json.NewEncoder(out)
	if err := s.reply(response{KnownCommands: []string{"get", "put", "close"}}); err != nil {
		return err
	}
	dec := json.NewDecoder(in)
	var handlers sync.WaitGroup
	defer handlers.Wait()
	defer s.pending.Wait()
	for {
		var req request
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		switch req.Command {
		case "close":
			handlers.Wait()
			s.pending.Wait()
			return s.reply(response{ID: req.ID})
		case "put":
			var body []byte
			if req.BodySize > 0 {
				if err := dec.Decode(&body); err != nil {
					return fmt.Errorf("put %d: body: %w", req.ID, err)
				}
			}
			if err := s.reply(s.put(req, body)); err != nil {
				return err
			}
		case "get":
			handlers.Go(func() {
				defer s.recoverReply(req.ID)
				if err := s.reply(s.get(req)); err != nil {
					fmt.Fprintln(os.Stderr, "cacheprog:", err)
				}
			})
		default:
			if err := s.reply(response{ID: req.ID, Err: "unknown command " + req.Command}); err != nil {
				return err
			}
		}
	}
}

func recoverLog() {
	if r := recover(); r != nil {
		fmt.Fprintln(os.Stderr, "cacheprog: panic:", r)
	}
}

func (s *Server) recoverReply(id int64) {
	if r := recover(); r != nil {
		fmt.Fprintln(os.Stderr, "cacheprog: panic:", r)
		if err := s.reply(response{ID: id, Miss: true}); err != nil {
			fmt.Fprintln(os.Stderr, "cacheprog:", err)
		}
	}
}

func (s *Server) reply(r response) error {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	return s.out.Encode(r)
}

func (s *Server) put(req request, body []byte) response {
	bk, mk := key("body", req.OutputID), key("meta", req.ActionID)
	m, err := json.Marshal(meta{OutputID: req.OutputID, Size: int64(len(body)), Time: s.Now()})
	if err == nil {
		err = s.Local.Put(bk, body)
	}
	if err == nil {
		err = s.Local.Put(mk, m)
	}
	if err != nil {
		return response{ID: req.ID, Err: err.Error()}
	}
	if s.Remote != nil {
		s.pending.Go(func() {
			defer recoverLog()
			if s.Remote.Put(bk, body) == nil {
				_ = s.Remote.Put(mk, m)
			}
		})
	}
	return response{ID: req.ID, DiskPath: s.Local.Path(bk)}
}

func (s *Server) get(req request) response {
	mk := key("meta", req.ActionID)
	raw, ok, err := s.lookup(mk)
	if err != nil || !ok {
		return response{ID: req.ID, Miss: true}
	}
	var m meta
	if json.Unmarshal(raw, &m) != nil {
		return response{ID: req.ID, Miss: true}
	}
	if _, local, _ := s.Local.Get(mk); !local {
		defer func() { _ = s.Local.Put(mk, raw) }()
	}
	bk := key("body", m.OutputID)
	path := s.Local.Path(bk)
	if _, err := os.Stat(path); err != nil {
		body, ok, err := s.lookup(bk)
		if err != nil || !ok || int64(len(body)) != m.Size || s.Local.Put(bk, body) != nil {
			return response{ID: req.ID, Miss: true}
		}
	}
	return response{ID: req.ID, OutputID: m.OutputID, Size: m.Size, Time: &m.Time, DiskPath: path}
}

func (s *Server) lookup(k cache.Key) ([]byte, bool, error) {
	if v, ok, err := s.Local.Get(k); ok && err == nil {
		return v, true, nil
	}
	if s.Remote == nil {
		return nil, false, nil
	}
	return s.Remote.Get(k)
}
