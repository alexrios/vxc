package files

import (
	"net/http"
)

func example3() {
	http.StatusText(200) //@ diag(re`Magic\ number:\ 200`)
}
