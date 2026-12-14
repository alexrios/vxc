package mirror

import "sync"

var (
	regexpFunctions = sync.OnceValue(func() []violation {
		return []violation{
			{
				targets:   typeBytes,
				kind:      kindFunction,
				pkg:       "regexp",
				caller:    "Match",
				args:      []int{1},
				altCaller: "MatchString",
			},
			{
				targets:   typeStrings,
				kind:      kindFunction,
				pkg:       "regexp",
				caller:    "MatchString",
				args:      []int{1},
				altCaller: "Match",
			},
		}
	})

	regexpRegexpMethods = sync.OnceValue(func() []violation {
		return []violation{
			{
				targets:    typeBytes,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "Match",
				args:       []int{0},
				altCaller:  "MatchString",
			},
			{
				targets:    typeStrings,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "MatchString",
				args:       []int{0},
				altCaller:  "Match",
			},
			{
				targets:    typeBytes,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindAllIndex",
				args:       []int{0},
				altCaller:  "FindAllStringIndex",
			},
			{
				targets:    typeStrings,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindAllStringIndex",
				args:       []int{0},
				altCaller:  "FindAllIndex",
			},
			{
				targets:    typeBytes,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindAllSubmatchIndex",
				args:       []int{0},
				altCaller:  "FindAllStringSubmatchIndex",
			},
			{
				targets:    typeStrings,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindAllStringSubmatchIndex",
				args:       []int{0},
				altCaller:  "FindAllSubmatchIndex",
			},
			{
				targets:    typeBytes,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindIndex",
				args:       []int{0},
				altCaller:  "FindStringIndex",
			},
			{
				targets:    typeStrings,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindStringIndex",
				args:       []int{0},
				altCaller:  "FindIndex",
			},
			{
				targets:    typeBytes,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindSubmatchIndex",
				args:       []int{0},
				altCaller:  "FindStringSubmatchIndex",
			},
			{
				targets:    typeStrings,
				kind:       kindMethod,
				pkg:        "regexp",
				structName: "Regexp",
				caller:     "FindStringSubmatchIndex",
				args:       []int{0},
				altCaller:  "FindSubmatchIndex",
			},
		}
	})
)
