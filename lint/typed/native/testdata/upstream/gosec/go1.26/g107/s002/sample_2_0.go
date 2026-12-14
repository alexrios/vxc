// Environmental variables are not considered as secure source
package main

import (
	"fmt"
	"io/ioutil"
	"net/http"
	"os"
)

func main() {
	url := os.Getenv("tainted_url")
	resp, err := http.Get(url) //@ diag("G107: Potential HTTP request made with variable url"), diag("G704: SSRF via taint analysis")
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		panic(err)
	}
	fmt.Printf("%s", body)
}
