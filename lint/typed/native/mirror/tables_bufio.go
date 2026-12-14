package mirror

import "sync"

var bufioMethods = sync.OnceValue(func() []violation {
	return []violation{
		{
			targets:    typeBytes,
			kind:       kindMethod,
			pkg:        "bufio",
			structName: "Writer",
			caller:     "Write",
			args:       []int{0},
			altCaller:  "WriteString",
		},
		{
			kind:       kindMethod,
			targets:    typeStrings,
			pkg:        "bufio",
			structName: "Writer",
			caller:     "WriteString",
			args:       []int{0},
			altCaller:  "Write",
		},
		{
			targets:    typeStrings,
			kind:       kindMethod,
			pkg:        "bufio",
			structName: "Writer",
			caller:     "WriteString",
			args:       []int{0},
			argsType:   typeRune,
			altCaller:  "WriteRune",
		},
	}
})
