package checker_test

import (
	"time"
)

func deferWithCall() {
	for {
		/*! Possible resource leak, 'defer' is called in the 'for' loop */
		defer println("test") //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
		break
	}

	for range []int{1, 2, 3, 4} {
		/*! Possible resource leak, 'defer' is called in the 'for' loop */
		defer println("test") //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
	}
}

func deferWithClosure() {
	for {
		/*! Possible resource leak, 'defer' is called in the 'for' loop */
		defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")

		break
	}

	for range []int{1, 2, 3, 4} {
		/*! Possible resource leak, 'defer' is called in the 'for' loop */
		defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
	}
}

func innerLoops() {
	for {
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")

			break
		}
		break
	}

	for {
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")

			break
		}
		break
	}

	for range []int{1, 2, 3, 4} {
		/*! Possible resource leak, 'defer' is called in the 'for' loop */
		defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")

		for range []int{1, 2, 3, 4} {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
		}
	}
}

func anonFunc() {
	func() {
		for range []int{1, 2, 3, 4} {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")

			for range []int{1, 2, 3, 4} {
				/*! Possible resource leak, 'defer' is called in the 'for' loop */
				defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			}
		}
	}()

	for {
		/*! Possible resource leak, 'defer' is called in the 'for' loop */
		defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
		break
	}

	func() {
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")

			for range []int{1, 2, 3, 4} {
				/*! Possible resource leak, 'defer' is called in the 'for' loop */
				defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			}

			break
		}

		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer func() {}() //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
	}()

	go func() {
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
	}()
}

func assignStmt() {
	f, ff := func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}, func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}

	fff := func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}

	var t = func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}

	var tt func() = func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}

	var _ = func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}

	_ = func() {
		{
			defer println(123)
			{
				defer println(123)
				for range []int{1, 2, 3} {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				}
				defer println(123)
			}
		}
	}

	var ttt = (func() {
		{
			defer println(123)
			for x := 0; x < 5; x++ {
				/*! Possible resource leak, 'defer' is called in the 'for' loop */
				defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			}
			defer println(123)
		}
	})

	var _ = (func() {
		{
			defer println(123)
			for range []int{1, 2, 3, 4} {
				/*! Possible resource leak, 'defer' is called in the 'for' loop */
				defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			}
			defer println(123)
		}
	})

	f()
	ff()
	fff()
	t()
	tt()
	ttt()
}

func contextBlock() {
	{
		go func() {
			for {
				/*! Possible resource leak, 'defer' is called in the 'for' loop */
				defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				break
			}
		}()
	}

	go (func() {
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
	})()

	{
		func() {
			for {
				/*! Possible resource leak, 'defer' is called in the 'for' loop */
				defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
				break
			}
		}()
	}

	{
		{
			func() {
				for {
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
					break
				}
			}()
		}
	}

	{
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
	}

	for {
		{
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
	}

	for range []int{1, 2, 3} {
		{
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
	}

	go func() {
		{
			for {
				{
					/*! Possible resource leak, 'defer' is called in the 'for' loop */
					defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
					break
				}
			}
		}
	}()
}

type x string

func funcArgs() {
	time.AfterFunc(time.Second, func() {
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
		}
	})

	{
		time.AfterFunc(time.Second, func() {
			{
				for {
					{
						/*! Possible resource leak, 'defer' is called in the 'for' loop */
						defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
						break
					}
				}
				defer println(123)
			}
		})
	}

	x("").closureExec(func() {
		defer println(123)
		for {
			/*! Possible resource leak, 'defer' is called in the 'for' loop */
			defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
			break
		}
		defer println(123)
	})

	h := x("")
	{
		go h.closureExec(func() {
			{
				defer println(123)
				{
					defer println(123)
					for range []int{1, 2, 3} {
						/*! Possible resource leak, 'defer' is called in the 'for' loop */
						defer println(123) //@ diag("deferInLoop: Possible resource leak, 'defer' is called in the 'for' loop") diag("commentFormatting: put a space between `//` and comment text")
					}
					defer println(123)
				}
			}
		})
	}
}

func (x x) closureExec(f func()) { f() }
