package mirror

import "sync"

var utf8Functions = sync.OnceValue(func() []violation {
	return []violation{
		{
			kind:      kindFunction,
			targets:   typeBytes,
			pkg:       "unicode/utf8",
			caller:    "Valid",
			args:      []int{0},
			altCaller: "ValidString",
		},
		{
			targets:   typeStrings,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "ValidString",
			args:      []int{0},
			altCaller: "Valid",
		},
		{
			targets:   typeBytes,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "FullRune",
			args:      []int{0},
			altCaller: "FullRuneInString",
		},
		{
			targets:   typeStrings,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "FullRuneInString",
			args:      []int{0},
			altCaller: "FullRune",
		},

		{
			targets:   typeBytes,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "RuneCount",
			args:      []int{0},
			altCaller: "RuneCountInString",
		},
		{
			targets:   typeStrings,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "RuneCountInString",
			args:      []int{0},
			altCaller: "RuneCount",
		},

		{
			targets:   typeBytes,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "DecodeLastRune",
			args:      []int{0},
			altCaller: "DecodeLastRuneInString",
		},
		{
			targets:   typeStrings,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "DecodeLastRuneInString",
			args:      []int{0},
			altCaller: "DecodeLastRune",
		},
		{
			targets:   typeBytes,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			caller:    "DecodeRune",
			args:      []int{0},
			altCaller: "DecodeRuneInString",
		},
		{
			targets:   typeStrings,
			kind:      kindFunction,
			pkg:       "unicode/utf8",
			args:      []int{0},
			caller:    "DecodeRuneInString",
			altCaller: "DecodeRune",
		},
	}
})
