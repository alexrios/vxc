package mirror

import "sync"

var httpTestMethods = sync.OnceValue(func() []violation {
	return []violation{
		{
			targets:    typeBytes,
			kind:       kindMethod,
			pkg:        "net/http/httptest",
			structName: "ResponseRecorder",
			caller:     "Write",
			args:       []int{0},
			altCaller:  "WriteString",
		},
		{
			targets:    typeStrings,
			kind:       kindMethod,
			pkg:        "net/http/httptest",
			structName: "ResponseRecorder",
			caller:     "WriteString",
			args:       []int{0},
			altCaller:  "Write",
		},
	}
})
