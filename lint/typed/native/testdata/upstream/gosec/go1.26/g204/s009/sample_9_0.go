// exec.Command from supplemental package sys/execabs
// using variable arguments
package main

import (
	"context"
	exec "golang.org/x/sys/execabs"
	"log"
	"os"
)

func main() {
	err := exec.CommandContext(context.Background(), os.Args[0], "5").Run() //@ diag("G204: Subprocess launched with a potential tainted input or cmd arguments")
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Command finished with error: %v", err)
}
