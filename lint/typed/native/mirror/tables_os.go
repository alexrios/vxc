package mirror

import "sync"

var osFileMethods = sync.OnceValue(func() []violation {
	return []violation{
		{
			targets:    typeBytes,
			kind:       kindMethod,
			pkg:        "os",
			structName: "File",
			caller:     "Write",
			args:       []int{0},
			altCaller:  "WriteString",
		},
		{
			targets:    typeStrings,
			kind:       kindMethod,
			pkg:        "os",
			structName: "File",
			caller:     "WriteString",
			args:       []int{0},
			altCaller:  "Write",
		},
	}
})
