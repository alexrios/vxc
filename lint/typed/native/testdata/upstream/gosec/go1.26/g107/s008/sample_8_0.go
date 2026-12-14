// An url provided as a function argument is not secure
package main

import (
	"fmt"
	"net/http"
)

func get(url string) {
	resp, err := http.Get(url) //@ diag("G107: Potential HTTP request made with variable url")
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println(resp.Status)
}
func main() {
	url := "http://127.0.0.1"
	get(url)
}
