package core

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
)

var gosecVersion = moduleVersion

// UseEnviron selects the version for the next run and returns its cache key.
func UseEnviron(env []string) string {
	if version, ok := lookupEnv(env, "GOSECGOVERSION"); ok {
		gosecVersion = sync.OnceValue(func() [3]int {
			return parseGoVersion(strings.TrimPrefix(version, "go"))
		})
		return "GOSECGOVERSION=" + version
	}
	gosecVersion = moduleVersion
	return ""
}

func lookupEnv(environ []string, name string) (string, bool) {
	for _, kv := range slices.Backward(environ) {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v, true
		}
	}
	return "", false
}

var moduleVersion = sync.OnceValue(func() [3]int {
	v := runtime.Version()
	var module struct{ GoVersion string }
	data, err := exec.Command("go", "list", "-m", "-json").CombinedOutput()
	if err == nil && json.NewDecoder(bytes.NewReader(data)).Decode(&module) == nil {
		v = module.GoVersion
	}
	return parseGoVersion(strings.TrimPrefix(v, "go"))
})

func parseGoVersion(v string) (out [3]int) {
	parts := regexp.MustCompile(`(\d+).(\d+)(?:.(\d+))?.*`).FindStringSubmatch(v)
	if parts != nil {
		for i := range out {
			out[i], _ = strconv.Atoi(parts[i+1])
		}
	}
	return out
}

// GoVersion returns the Go version gosec's rules check against.
func GoVersion() (int, int, int) {
	v := gosecVersion()
	return v[0], v[1], v[2]
}
