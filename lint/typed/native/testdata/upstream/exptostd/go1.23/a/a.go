package a

import (
	"golang.org/x/exp/constraints" //@ diag(re`may be replaced by .cmp.`)
	"golang.org/x/exp/maps"        //@ diag(re`may be replaced by .maps.`)
	"golang.org/x/exp/slices"      //@ diag(re`may be replaced by .slices.`)
)

func Larger[T constraints.Ordered](a, b T) T { //@ diag(re`can be replaced by cmp.Ordered`)
	if a > b {
		return a
	}
	return b
}

func Maps(m, n map[string]int) {
	_ = maps.Keys(m)                                                 //@ diag(re`maps.Keys\(\) can be replaced by`)
	_ = maps.Values(m)                                               //@ diag(re`maps.Values\(\) can be replaced by`)
	_ = maps.Equal(m, n)                                             //@ diag(re`maps.Equal\(\) can be replaced by maps.Equal\(\)`)
	_ = maps.EqualFunc(m, n, func(a, b int) bool { return a == b })  //@ diag(re`maps.EqualFunc\(\) can be replaced`)
	_ = maps.Clone(m)                                                //@ diag(re`maps.Clone\(\) can be replaced`)
	maps.Copy(m, n)                                                  //@ diag(re`maps.Copy\(\) can be replaced`)
	maps.DeleteFunc(m, func(k string, v int) bool { return v == 0 }) //@ diag(re`maps.DeleteFunc\(\) can be replaced`)
	maps.Clear(m)                                                    //@ diag(re`maps.Clear\(\) can be replaced by clear\(\)`)
}

func Slices(s, t []int) {
	_ = slices.Equal(s, t)
	_ = slices.Index(s, 1)
	_ = slices.Contains(s, 1)
	slices.Sort(s)
	slices.SortFunc(s, func(a, b int) int { return a - b })
	_ = slices.Max(s)
	slices.Reverse(s)
	_ = slices.Clone(s)
}
