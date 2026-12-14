package config

import (
	"regexp"
	"sync"

	"github.com/versatile-sh/vxc/lint/typed/native/ireturn/internal/types"
)

type defaultConfig struct {
	List []string

	once  sync.Once
	quick uint8
	list  []*regexp.Regexp
}

func (config *defaultConfig) Has(i types.IFace) bool {
	config.once.Do(config.compileList)

	if config.quick&uint8(i.Type) > 0 {
		return true
	}

	if i.Type&types.NamedInterface == 0 && i.Type&types.NamedStdInterface == 0 {
		return false
	}

	for _, re := range config.list {
		if re.MatchString(i.Name) {
			return true
		}
	}

	return false
}

func (config *defaultConfig) compileList() {
	for _, str := range config.List {
		switch str {
		case types.NameError:
			config.quick |= uint8(types.ErrorInterface)
		case types.NameEmpty:
			config.quick |= uint8(types.EmptyInterface)
		case types.NameAnon:
			config.quick |= uint8(types.AnonInterface)
		case types.NameStdLib:
			config.quick |= uint8(types.NamedStdInterface)
		case types.NameGeneric:
			config.quick |= uint8(types.Generic)
		}

		if re, err := regexp.Compile(str); err == nil {
			config.list = append(config.list, re)
		}
	}
}
