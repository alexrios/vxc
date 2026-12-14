package prof

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
)

type stableMemo struct{ B, O int64 }

func binaryHash(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))[:24]
}

func flagChangesSinceLastExecution(bin string, tests map[string]*TestProfile) {
	key := binaryHash(bin)
	if key == "" {
		return
	}
	path := filepath.Join(cacheBase(), "stable-"+key+".json")
	var prev map[string]stableMemo
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &prev)
	}
	next := map[string]stableMemo{}
	for name, t := range tests {
		if !t.AllocStable {
			continue
		}
		cur := stableMemo{t.AllocStableBytes, t.AllocStableObjs}
		next[name] = cur
		if was, ok := prev[name]; ok && was != cur && !t.AllocStableVaries {
			t.AllocStableVaries = true
			t.AllocStableCause = fmt.Sprintf("process: allocation differs from the previous execution of the same build (%d B / %d objects then, %d B / %d now)", was.B, was.O, cur.B, cur.O)
		}
	}
	data, err := json.Marshal(next)
	if err != nil || os.MkdirAll(filepath.Dir(path), 0o700) != nil {
		return
	}
	tmp := path + "." + strconv.Itoa(os.Getpid())
	if os.WriteFile(tmp, data, 0o600) == nil {
		_ = os.Rename(tmp, path)
	}
}
