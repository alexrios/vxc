package ginkgolinterb1

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("length", func() {
	It("len", func() {
		s := []int{1}
		Expect(len(s)).To(Equal(1))               // want "wrong length assertion"
		Expect(len(s)).ToNot(Equal(0))            // want "wrong length assertion"
		Expect(len(s)).To(BeZero())               // want "wrong length assertion"
		Expect(len(s) == 1).To(BeTrue())          // want "wrong length assertion"
		Expect(len(s)).To(BeNumerically("==", 1)) // want "wrong length assertion"
		Expect(len(s)).To(BeNumerically("!=", 0)) // want "wrong length assertion"
		Expect(len(s)).To(BeNumerically(">", 0))  // want "wrong length assertion"
		Expect(len(s) > 0).To(BeTrue())           // want "wrong comparison assertion"
		Expect(len(s)).To(Equal(0))               // want "wrong length assertion"
		Expect(len(s) != 0).To(BeFalse())         // want "wrong length assertion"
		Expect(len(s) == 3).To(BeTrue())          // want "wrong length assertion"
		Expect(len(s)).To(BeEmpty())
	})
	It("cap", func() {
		c := []int{1}
		Expect(cap(c)).To(Equal(1))              // want "wrong cap assertion"
		Expect(cap(c)).To(BeNumerically(">", 0)) // want "wrong cap assertion"
		Expect(cap(c) == 2).To(BeTrue())         // want "wrong cap assertion"
		Expect(cap(c)).To(BeZero())              // want "wrong cap assertion"
	})
})

var _ = Describe("comparison and nil", func() {
	It("comparison", func() {
		a, b := 1, 2
		Expect(a == b).To(BeTrue()) // want "wrong comparison assertion"
		Expect(a != b).To(BeTrue()) // want "wrong comparison assertion"
		Expect(a > b).To(BeTrue())
		Expect(a <= b).To(BeTrue())
		Expect(a < b).To(BeFalse())
		Expect(a >= b).To(BeFalse())
	})
	It("nil", func() {
		var p *int
		Expect(p).To(Equal(nil))      // want "wrong nil assertion"
		Expect(p == nil).To(BeTrue()) // want "wrong nil assertion"
	})
	It("pointer", func() {
		var p *int
		var q int
		Expect(p).To(Equal(q)) // want "comparing a pointer to a value will always fail"
	})
})
