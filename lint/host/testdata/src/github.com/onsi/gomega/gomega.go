package gomega

import "github.com/onsi/gomega/types"

func Expect(actual any, extra ...any) types.Assertion                       { return nil }
func Equal(expected any) types.GomegaMatcher                                { return nil }
func BeNil() types.GomegaMatcher                                            { return nil }
func BeTrue() types.GomegaMatcher                                           { return nil }
func BeZero() types.GomegaMatcher                                           { return nil }
func HaveLen(count int) types.GomegaMatcher                                 { return nil }
func HaveOccurred() types.GomegaMatcher                                     { return nil }
func BeNumerically(comparator string, compareTo ...any) types.GomegaMatcher { return nil }
func BeEmpty() types.GomegaMatcher                                          { return nil }
func HaveCap(count int) types.GomegaMatcher                                 { return nil }
func BeFalse() types.GomegaMatcher                                          { return nil }
func BeIdenticalTo(expected any) types.GomegaMatcher                        { return nil }
func HaveValue(matcher types.GomegaMatcher) types.GomegaMatcher             { return nil }
