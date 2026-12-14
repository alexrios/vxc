package mirror

import "sync"

var (
	maphashFunctions = sync.OnceValue(func() []violation {
		return []violation{
			{
				targets:   typeBytes,
				kind:      kindFunction,
				pkg:       "hash/maphash",
				caller:    "Bytes",
				args:      []int{1},
				altCaller: "String",
			},
			{
				targets:   typeStrings,
				kind:      kindFunction,
				pkg:       "hash/maphash",
				caller:    "String",
				args:      []int{1},
				altCaller: "Bytes",
			},
		}
	})

	maphashMethods = sync.OnceValue(func() []violation {
		return []violation{
			{
				targets:    typeBytes,
				kind:       kindMethod,
				pkg:        "hash/maphash",
				structName: "Hash",
				caller:     "Write",
				args:       []int{0},
				altCaller:  "WriteString",
			},
			{
				targets:    typeStrings,
				kind:       kindMethod,
				pkg:        "hash/maphash",
				structName: "Hash",
				caller:     "WriteString",
				args:       []int{0},
				altCaller:  "Write",
			},
		}
	})
)
