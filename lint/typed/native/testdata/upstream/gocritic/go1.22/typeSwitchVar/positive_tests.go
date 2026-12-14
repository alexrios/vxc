package checker_test

type point struct {
	x int
	y int
}

func f1() int {
	var v interface{} = point{1, 2}

	/*! 2 cases can benefit from type switch with assignment */
	switch v.(type) { //@ diag(`typeSwitchVar: 2 cases can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
	case int:
		return v.(int)
	case point:
		return v.(point).x + v.(point).y
	default:
		return 0
	}
}

func f2() int {
	xs := [][]interface{}{
		{1, 2, 3},
	}

	/*! 1 case can benefit from type switch with assignment */
	switch xs[0][0].(type) { //@ diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
	default:
		return 0
	case []int:
		return xs[0][0].([]int)[0]
	}
}

func f3() int {
	type nested struct {
		a struct {
			b struct {
				value interface{}
			}
		}
	}
	var v nested
	v.a.b.value = 10

	/*! 1 case can benefit from type switch with assignment */
	switch v.a.b.value.(type) { //@ diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
	case int8, int16:
		return 16
	case int32:
		return 32
	case int:
		return v.a.b.value.(int)
	}
	return 0
}

func f4(x, y interface{}) int {
	switch x.(type) {
	case int:
		/*! 1 case can benefit from type switch with assignment */
		switch y.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
		case int:
			// shadows outer x, so checker should not trigger.
			x := interface{}(1)
			return x.(int) + y.(int)
		}
	case float32, float64:
		/*! 2 cases can benefit from type switch with assignment */
		switch x.(type) { //@ diag(`typeSwitchVar: 2 cases can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
		case float32:
			return int(x.(float32))
		case float64:
			return int(x.(float64))
		}
	default:
		/*! 1 case can benefit from type switch with assignment */
		switch x.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
		case int32:
			return int(x.(int32))
		}
	}
	return 0
}

func f5(x, y, z interface{}) int {
	/*! 1 case can benefit from type switch with assignment */
	switch x.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
	case int:
		/*! 1 case can benefit from type switch with assignment */
		switch y.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
		case int:
			/*! 1 case can benefit from type switch with assignment */
			switch z.(type) { //@ diag(`singleCaseSwitch: should rewrite switch statement to if statement`) diag(`typeSwitchVar: 1 case can benefit from type switch with assignment`) diag("commentFormatting: put a space between `//` and comment text")
			case int:
				return x.(int) + y.(int) + z.(int)
			}
		}
	}
	return 0
}
