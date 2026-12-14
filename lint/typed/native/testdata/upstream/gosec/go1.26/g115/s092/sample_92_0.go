package main

func coverageProp(x int) {
	// SUB val - x
	{
		a := 10
		b := 100 - a // 90
		_ = int8(b)
	}
	// MUL neg defined
	{
		a := 10
		b := a * -5 // -50
		_ = int8(b)
	}
	// QUO neg defined
	{
		a := 100
		b := a / -2 // -50
		_ = int8(b)
	}
	// REM neg
	{
		a := -50
		b := a % 10
		_ = int8(b)
	}
	// Square (isSameOrRelated)
	{
		a := 10
		b := a * a // 100
		_ = int8(b)
	}
	_ = x
}
