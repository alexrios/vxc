package primekill

var level int

func Advance() { level++ }

func Reset() {
	level = 0
}

func Level() int { return level }
