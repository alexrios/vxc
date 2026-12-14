package mixed

import (
	"crypto/tls"
	"database/sql"
	"fmt"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
)

func Handler(w http.ResponseWriter, r *http.Request) {
	db, err := sql.Open("x", "y")
	if err != nil {
		return
	}
	q := fmt.Sprintf("SELECT * FROM users WHERE name = '%s'", r.URL.Query().Get("name"))
	rows, err := db.Query(q)
	if err == nil {
		rows.Close()
	}
	cmd := exec.Command(r.FormValue("cmd"))
	_ = cmd.Run()
	path := r.URL.Query().Get("file")
	data, err := os.ReadFile(path)
	if err == nil {
		w.Write(data)
	}
	fmt.Fprintf(w, "%d", rand.Intn(10))
	_ = &tls.Config{MinVersion: tls.VersionTLS10, InsecureSkipVerify: true}
	var big int64 = 1 << 40
	fmt.Println(int32(big))
	http.Redirect(w, r, r.URL.Query().Get("next"), http.StatusFound)
}

func Serve() {
	_ = http.ListenAndServe(":8080", nil)
}
