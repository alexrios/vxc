package config

import (
	"errors"
	"flag"
	"strings"

	"github.com/versatile-sh/vxc/lint/typed/native/ireturn/internal/types"
)

// Validator decides whether an interface found in a return position is reported.
type Validator interface {
	IsValid(i types.IFace) bool
}

// ErrCollisionOfInterests is returned when both allow and reject lists are set.
var ErrCollisionOfInterests = errors.New("can't have both `-accept` and `-reject` specified at same time")

func defaultValidatorConfig() *allowConfig {
	return allowAll([]string{
		types.NameEmpty,
		types.NameError,
		types.NameAnon,
		types.NameStdLib,
	})
}

// New is factory function that return allowConfig or rejectConfig depending
// on provided arguments.
func New(fs *flag.FlagSet) (Validator, error) {
	var (
		allowList  = toSlice(getFlagVal(fs, "allow"))
		rejectList = toSlice(getFlagVal(fs, "reject"))
	)

	if len(allowList) != 0 && len(rejectList) != 0 {
		return nil, ErrCollisionOfInterests
	}

	switch {
	case len(allowList) > 0:
		return allowAll(allowList), nil
	case len(rejectList) > 0:
		return rejectAll(rejectList), nil
	}

	return defaultValidatorConfig(), nil
}

// both constants used to cleanup items provided in comma separated list.
const (
	SepTab   string = " "
	SepSpace string = "	"
)

func toSlice(s string) []string {
	var results []string

	for _, pattern := range strings.Split(s, ",") {
		pattern = strings.Trim(pattern, SepTab+SepSpace)
		if pattern != "" {
			results = append(results, pattern)
		}
	}

	return results
}

func getFlagVal(fs *flag.FlagSet, name string) string {
	flg := fs.Lookup(name)

	if flg == nil {
		return ""
	}

	return flg.Value.String()
}
