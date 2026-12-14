package stdlibdoclink

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/godoclint/check/stdlibdoclink/internal"
)

//go:embed stdlib.json
var stdlibRaw []byte

var stdlib = sync.OnceValue(func() internal.Stdlib {
	v, _ := parseStdlib()
	return v
})

func parseStdlib() (internal.Stdlib, error) {
	result := internal.Stdlib{}
	if err := json.NewDecoder(bytes.NewReader(stdlibRaw)).Decode(&result); err != nil {
		return internal.Stdlib{}, err
	}
	return result, nil
}
