package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/versatile-sh/vxc/kit/config"
	"github.com/versatile-sh/vxc/kit/proc"
	"github.com/versatile-sh/vxc/lint/rules"
	"github.com/versatile-sh/vxc/lint/typedapi"
)

const (
	engineEnv     = "VXLINT_TYPED_ENGINE"
	executableEnv = "VXLINT_TYPED_EXECUTABLE"
	typedBinary   = "vxlint-typed"
	workerCommand = "typed-worker"
	maxSocketPath = 100
)

type placement struct {
	engine     string
	executable string
}

func choosePlacement(flagEngine, flagExe string, daemon bool, cfg *rules.Config, getenv func(string) string) (placement, error) {
	p := placement{engine: "auto"}
	if cfg != nil {
		p.engine = cmp(string(cfg.Engine), p.engine)
		p.executable = cfg.EngineExe
	}
	if daemon {
		p.engine = "daemon"
	}
	p.engine = cmp(flagEngine, cmp(getenv(engineEnv), p.engine))
	p.executable = cmp(flagExe, cmp(getenv(executableEnv), p.executable))
	if !slices.Contains(config.Engines, p.engine) {
		return p, fmt.Errorf("unknown typed engine %q; known: %s", p.engine, strings.Join(config.Engines, ", "))
	}
	return p, nil
}

func cmp(first, fallback string) string {
	if first != "" {
		return first
	}
	return fallback
}

type typedRunner func(typedapi.Request) (typedapi.Outcome, error)

type sessionHost interface {
	NewSession() func(context.Context, typedapi.Request) (typedapi.Outcome, error)
}

func (t Tool) runner(p placement, errOut io.Writer) (typedRunner, error) {
	local := func(r typedapi.Request) (typedapi.Outcome, error) { return t.Host.Run(context.Background(), r) }
	switch p.engine {
	case "inprocess":
		if t.Host == nil {
			return nil, errors.New("this vxlint build does not link the typed engine; use -typed-engine subprocess or daemon, or install the full vxlint")
		}
		return local, nil
	case "auto":
		if t.Host != nil {
			return local, nil
		}
	case "daemon":
		return t.inDaemon(p, errOut), nil
	}
	return t.inSubprocess(p), nil
}

func (t Tool) openTypedSession(p placement, errOut io.Writer) (typedRunner, func(), error) {
	noop := func() {}
	localSession := func() typedRunner {
		if sh, ok := t.Host.(sessionHost); ok {
			run := sh.NewSession()
			return func(r typedapi.Request) (typedapi.Outcome, error) { return run(context.Background(), r) }
		}
		return func(r typedapi.Request) (typedapi.Outcome, error) { return t.Host.Run(context.Background(), r) }
	}
	switch p.engine {
	case "inprocess":
		if t.Host == nil {
			return nil, noop, errors.New("this vxlint build does not link the typed engine; use -typed-engine subprocess or daemon, or install the full vxlint")
		}
		return localSession(), noop, nil
	case "auto":
		if t.Host != nil {
			return localSession(), noop, nil
		}
	case "daemon":
		return t.inDaemon(p, errOut), noop, nil
	}
	sess := &subprocessSession{tool: t, place: p}
	return sess.run, sess.close, nil
}

type subprocessSession struct {
	mu      sync.Mutex
	tool    Tool
	place   placement
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  io.ReadCloser
	stderr  bytes.Buffer
	release func()
}

func (s *subprocessSession) startLocked() error {
	cmd, err := s.tool.engineCommand(s.place, workerCommand, "-session")
	if err != nil {
		return err
	}
	s.stderr.Reset()
	cmd.Stderr = &s.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return err
	}
	release, err := proc.Start(cmd)
	if err != nil {
		return fmt.Errorf("typed engine %s: %w", cmd.Path, err)
	}
	s.cmd = cmd
	s.stdin = stdin
	s.stdout = stdout
	s.release = release
	return nil
}

func (s *subprocessSession) closeLocked() []byte {
	if s.cmd == nil {
		return nil
	}
	_ = s.stdin.Close()
	_ = s.cmd.Wait()
	s.release()
	out := bytes.Clone(s.stderr.Bytes())
	s.cmd = nil
	s.stdin = nil
	s.stdout = nil
	s.release = nil
	return out
}

func (s *subprocessSession) run(r typedapi.Request) (typedapi.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cmd == nil {
		if err := s.startLocked(); err != nil {
			return typedapi.Outcome{}, err
		}
	}
	r.Build = typedapi.Release()
	o, askErr := typedapi.Ask(s.stdin, s.stdout, r)
	if askErr != nil {
		path := s.cmd.Path
		stderr := s.closeLocked()
		return typedapi.Outcome{}, fmt.Errorf("typed engine %s: %w%s", path, askErr, suffix(stderr))
	}
	return o, nil
}

func (s *subprocessSession) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeLocked()
}

func (t Tool) engineCommand(p placement, args ...string) (*exec.Cmd, error) {
	exe, prefix, err := t.locate(p.executable)
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(context.Background(), exe, append(prefix, args...)...), nil
}

func (t Tool) locate(explicit string) (string, []string, error) {
	if explicit != "" {
		return explicit, nil, nil
	}
	self, err := os.Executable()
	if err == nil && t.Host != nil {
		return self, t.Self, nil
	}
	engine, install := cmp(t.Engine, typedBinary), cmp(t.Install, "go install github.com/versatile-sh/vxc/lint/cmd/vxlint-typed@latest")
	tried := []string{}
	if err == nil {
		sibling := filepath.Join(filepath.Dir(self), engine)
		if _, err := os.Stat(sibling); err == nil {
			return sibling, nil, nil
		}
		tried = append(tried, sibling)
	}
	if p, err := exec.LookPath(engine); err == nil {
		return p, nil, nil
	}
	tried = append(tried, engine+" on PATH")
	return "", nil, fmt.Errorf("no typed engine: this build does not link it and none of %s exists; install it with `%s`, set -typed-executable, or use -typed-engine off", strings.Join(tried, ", "), install)
}

func (t Tool) inSubprocess(p placement) typedRunner {
	return func(r typedapi.Request) (typedapi.Outcome, error) {
		cmd, err := t.engineCommand(p, workerCommand)
		if err != nil {
			return typedapi.Outcome{}, err
		}
		r.Build = typedapi.Release()
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return typedapi.Outcome{}, err
		}
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return typedapi.Outcome{}, err
		}
		release, err := proc.Start(cmd)
		if err != nil {
			return typedapi.Outcome{}, fmt.Errorf("typed engine %s: %w", cmd.Path, err)
		}
		defer release()
		o, askErr := typedapi.Ask(stdin, stdout, r)
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil && askErr == nil {
			askErr = err
		}
		if askErr != nil {
			return typedapi.Outcome{}, fmt.Errorf("typed engine %s: %w%s", cmd.Path, askErr, suffix(stderr.Bytes()))
		}
		return o, nil
	}
}

func suffix(stderr []byte) string {
	if s := bytes.TrimSpace(stderr); len(s) > 0 {
		return ": " + string(s)
	}
	return ""
}

func (t Tool) inDaemon(p placement, errOut io.Writer) typedRunner {
	return func(r typedapi.Request) (typedapi.Outcome, error) {
		r.Build = typedapi.Release()
		o, err := t.askDaemon(p, r)
		if err == nil {
			return o, nil
		}
		fallback := "running in this process"
		if t.Host == nil {
			fallback = "running it in a subprocess"
		}
		fmt.Fprintf(errOut, "warning: no vxlint daemon (%v); %s\n", err, fallback)
		if t.Host != nil {
			return t.Host.Run(context.Background(), r)
		}
		return t.inSubprocess(p)(r)
	}
}

const requestWriteTimeout = 10 * time.Second

var (
	daemonIdleTimeout = 30 * time.Second
	daemonStopTimeout = 5 * time.Second
)

type idleReader struct {
	conn net.Conn
	idle time.Duration
}

func (r idleReader) Read(p []byte) (int, error) {
	_ = r.conn.SetReadDeadline(time.Now().Add(r.idle))
	return r.conn.Read(p)
}

func dial(ctx context.Context, sock string) (net.Conn, error) {
	return new(net.Dialer).DialContext(ctx, "unix", sock)
}

func socketPath() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(typedapi.BuildVersion()))
	name := hex.EncodeToString(sum[:8]) + ".sock"
	sock := filepath.Join(base, "vxc", "daemon", name)
	if len(sock) <= maxSocketPath {
		return sock, nil
	}
	sock = filepath.Join(os.TempDir(), "vxc-"+strconv.Itoa(os.Getuid()), name)
	if len(sock) <= maxSocketPath {
		return sock, nil
	}
	return filepath.Join("/tmp", "vxc-"+strconv.Itoa(os.Getuid()), name), nil
}

func (t Tool) askDaemon(p placement, r typedapi.Request) (typedapi.Outcome, error) {
	sock, err := socketPath()
	if err != nil {
		return typedapi.Outcome{}, err
	}
	conn, err := dial(context.Background(), sock)
	if err != nil {
		if conn, err = t.startDaemon(p, sock); err != nil {
			return typedapi.Outcome{}, err
		}
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(requestWriteTimeout))
	return typedapi.Ask(conn, idleReader{conn: conn, idle: daemonIdleTimeout}, r)
}

func (t Tool) startDaemon(p placement, sock string) (net.Conn, error) {
	cmd, err := t.engineCommand(p, "daemon", "-socket", sock)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
		return nil, err
	}
	logf, err := os.OpenFile(strings.TrimSuffix(sock, ".sock")+".log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	defer logf.Close()
	cmd.Stdout, cmd.Stderr = logf, logf
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	_ = cmd.Process.Release()
	var last error
	for range 100 {
		conn, err := dial(context.Background(), sock)
		if err == nil {
			return conn, nil
		}
		last = err
		time.Sleep(20 * time.Millisecond)
	}
	return nil, last
}

func (t Tool) daemonCmd(args []string, errOut io.Writer) error {
	fs := flag.NewFlagSet("vxlint daemon", flag.ContinueOnError)
	fs.SetOutput(errOut)
	idle := fs.Duration("idle", 15*time.Minute, "exit after this long without a request")
	sock := fs.String("socket", "", "socket path (default: under vxc/daemon in the user cache directory, one per vxlint build)")
	stop := fs.Bool("stop", false, "stop the daemon of this build, if one runs")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if *sock == "" {
		p, err := socketPath()
		if err != nil {
			return err
		}
		*sock = p
	}
	if *stop {
		return stopDaemon(*sock)
	}
	if t.Host == nil {
		return errors.New("this vxlint build does not link the typed engine; run vxlint-typed daemon, or let -typed-engine daemon start it")
	}
	return t.Host.Serve(*sock, *idle)
}

func stopDaemon(sock string) error {
	conn, err := dial(context.Background(), sock)
	if err != nil {
		return nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(daemonStopTimeout))
	_, err = typedapi.Ask(conn, conn, typedapi.Request{Stop: true})
	return err
}

func (t Tool) worker(args []string, stdin io.Reader, stdout io.Writer) error {
	if t.Host == nil {
		return errors.New("this vxlint build does not link the typed engine")
	}
	if !slices.Contains(args, "-session") {
		_, err := typedapi.RespondContext(context.Background(), stdin, stdout, func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
			return t.runPreferringDaemon(ctx, r)
		})
		return err
	}
	local := t.Host.Run
	if sh, ok := t.Host.(sessionHost); ok {
		local = sh.NewSession()
	}
	for handled := 0; ; handled++ {
		stop, err := typedapi.RespondContext(context.Background(), stdin, stdout, func(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
			return t.runPreferringDaemonWith(ctx, r, local)
		})
		if err != nil {
			if handled > 0 && errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if stop {
			return nil
		}
	}
}

func (t Tool) runPreferringDaemon(ctx context.Context, r typedapi.Request) (typedapi.Outcome, error) {
	return t.runPreferringDaemonWith(ctx, r, t.Host.Run)
}

func (t Tool) runPreferringDaemonWith(ctx context.Context, r typedapi.Request, local func(context.Context, typedapi.Request) (typedapi.Outcome, error)) (typedapi.Outcome, error) {
	if sock, err := socketPath(); err == nil {
		if conn, err := dial(ctx, sock); err == nil {
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			r.Build = typedapi.Release()
			r.ExportsLate = false
			_ = conn.SetWriteDeadline(time.Now().Add(requestWriteTimeout))
			o, err := typedapi.Ask(conn, idleReader{conn: conn, idle: daemonIdleTimeout}, r)
			stop()
			_ = conn.Close()
			if err == nil {
				return o, nil
			}
		}
	}
	return local(ctx, r)
}
