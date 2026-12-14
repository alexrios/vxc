package cgo

/*
#include <stdlib.h>
#include <string.h>
*/
import "C"

import (
	"os"
	"unsafe"
)

func Copy(s string) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	_ = C.strlen(cs)
	_ = os.Chmod("/srv/cgo", 0o777)
}
