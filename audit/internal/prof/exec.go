package prof

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/versatile-sh/vxc/audit/internal/procgroup"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const textBusyRetries = 8

// ListTests returns the top-level Test functions of a test binary.
func ListTests(ctx context.Context, bin, dir string) ([]string, error) {
	cmd := exec.CommandContext(ctx, bin, "-test.list", "^Test")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("list tests: %w", err)
	}
	var names []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "Test") && !strings.ContainsAny(l, " \t") && l != "TestMain" {
			names = append(names, l)
		}
	}
	return names, nil
}

// RunSpec is one execution of a test binary.
type RunSpec struct {
	Binary    string
	Dir       string
	Run       string
	Count     int
	CPU       string
	Mem       string
	MemRate   int
	Env       []string
	Extra     []string
	Verbose   bool
	Native    bool
	CPUs      string
	Timeout   time.Duration
	OutputDir string
}

const nativeTimeout = 10 * time.Minute

// RunResult is the outcome of one execution: wall and process CPU time, exit status and combined output.
type RunResult struct {
	Wall   time.Duration
	CPU    time.Duration
	Passed bool
	Output string
}

func (s RunSpec) args() []string {
	if s.Native {
		return s.nativeArgs()
	}
	args := []string{"-test.run", s.Run}
	if s.Count > 1 {
		args = append(args, "-test.count", strconv.Itoa(s.Count))
	}
	if s.CPU != "" {
		args = append(args, "-test.cpuprofile", s.CPU)
	}
	if s.Mem != "" {
		args = append(args, "-test.memprofile", s.Mem, "-test.benchmem", "-test.memprofilerate", strconv.Itoa(s.MemRate))
	}
	if s.Verbose {
		args = append(args, "-test.v")
	}
	args = append(args, s.Extra...)
	if s.Timeout > 0 {
		args = append(args, "-test.timeout", s.Timeout.String())
	}
	return args
}

func (s RunSpec) nativeArgs() []string {
	timeout := s.Timeout
	if timeout <= 0 {
		timeout = nativeTimeout
	}
	outputDir := s.OutputDir
	if outputDir == "" {
		outputDir = s.Dir
	}
	args := []string{"-test.paniconexit0", "-test.timeout=" + shortDuration(timeout), "-test.outputdir=" + outputDir, "-test.count=" + strconv.Itoa(max(s.Count, 1)), "-test.run=" + s.Run}
	if s.CPU != "" {
		args = append(args, "-test.cpuprofile="+s.CPU)
	}
	if s.Mem != "" {
		args = append(args, "-test.memprofile="+s.Mem, "-test.memprofilerate="+strconv.Itoa(s.MemRate))
	}
	if s.Verbose {
		args = append(args, "-test.v=true")
	}
	return append(args, s.Extra...)
}

// Clock reads the wall time Exec reports; the command wires it, nil leaves Wall at zero.
var Clock func() time.Time

func clock() time.Time {
	if Clock == nil {
		return time.Time{}
	}
	return Clock()
}

// Exec runs the binary once and times it, retrying while a concurrent fork still holds the freshly copied binary open for writing.
func Exec(ctx context.Context, s RunSpec) (RunResult, error) {
	bin := s.Binary
	profiledDir := ""
	if s.Native {
		profiledDir = s.OutputDir
	}
	if placed, cleanup, err := goTestBinary(bin, profiledDir); err == nil {
		defer cleanup()
		bin = placed
	}
	name, args := bin, s.args()
	if ts, err := exec.LookPath("taskset"); err == nil && s.CPUs != "" {
		name, args = ts, append([]string{"-c", s.CPUs, bin}, args...)
	}
	var cmd *exec.Cmd
	var out bytes.Buffer
	var err error
	var start time.Time
	for attempt := 0; ; attempt++ {
		cmd = exec.CommandContext(ctx, name, args...)
		cmd.Dir = s.Dir
		cmd.Env = goTestEnv(append(cmd.Environ(), s.Env...), s.Dir)
		procgroup.Isolate(cmd)
		out.Reset()
		cmd.Stdout, cmd.Stderr = &out, &out
		start = clock()
		err = cmd.Run()
		if !errors.Is(err, syscall.ETXTBSY) || attempt == textBusyRetries {
			break
		}
		time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
	}
	res := RunResult{Wall: clock().Sub(start), Passed: err == nil, Output: out.String()}
	if st := cmd.ProcessState; st != nil {
		res.CPU = st.UserTime() + st.SystemTime()
	}
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		return res, fmt.Errorf("run %s: %w", filepath.Base(s.Binary), err)
	}
	return res, nil
}

func readProfile(path string) (*Profile, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return &Profile{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read profile: %w", err)
	}
	if len(data) == 0 {
		return &Profile{}, nil
	}
	return Decode(data)
}

// shortDuration formats d like Duration.String or as whole seconds, whichever is closer in length to go test's default, so a long timeout keeps that flag's length.
func shortDuration(d time.Duration) string {
	long := d.String()
	if d%time.Second != 0 {
		return long
	}
	short := strconv.FormatInt(int64(d/time.Second), 10) + "s"
	ref := len(nativeTimeout.String())
	if abs(len(short)-ref) < abs(len(long)-ref) {
		return short
	}
	return long
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
