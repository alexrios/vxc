package a_ignore_anything

func A() string {
	line := "anything anything and the the" //@ diag(re`Duplicate words \(the\) found`)
	return line
}
