package main

func f(_ uint64) {}

func nestedSwitch(x int32) {
	switch {
	case x > 0:
		switch {
		case true:
			f(uint64(x))
		}
	}
}
