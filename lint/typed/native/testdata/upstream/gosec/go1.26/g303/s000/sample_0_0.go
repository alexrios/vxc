package samples

import (
	"fmt"
	"io/ioutil"
	"os"
	"path"
	"path/filepath"
)

func main() {
	err := ioutil.WriteFile("/tmp/demo2", []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	f, err := os.Create("/tmp/demo2") //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile")
	if err != nil {
		fmt.Println("Error while writing!")
	} else if err = f.Close(); err != nil {
		fmt.Println("Error while closing!")
	}
	err = os.WriteFile("/tmp/demo2", []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	err = os.WriteFile("/usr/tmp/demo2", []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	err = os.WriteFile("/tmp/"+"demo2", []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	err = os.WriteFile(os.TempDir()+"/demo2", []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	err = os.WriteFile(path.Join("/var/tmp", "demo2"), []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	err = os.WriteFile(path.Join(os.TempDir(), "demo2"), []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
	err = os.WriteFile(filepath.Join(os.TempDir(), "demo2"), []byte("This is some data"), 0644) //@ diag("G303: File creation in shared tmp directory without using ioutil.Tempfile"), diag("G306: Expect WriteFile permissions to be 0600 or less")
	if err != nil {
		fmt.Println("Error while writing!")
	}
}
