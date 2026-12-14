package main

import (
	"fmt"
	"strconv"
)

func main() {
	fmt.Println(hotLoop(200_000), coldLoop(2_000))
}

func hotLoop(n int) int {
	sum := 0
	for i := range n {
		sum += digitSum(i)
	}
	return sum
}

func digitSum(n int) int {
	s := 0
	for _, r := range strconv.Itoa(n) {
		s += int(r - '0')
	}
	return s
}

func coldLoop(n int) int {
	sum := 0
	for i := range n {
		sum += i % 7
	}
	return sum
}
