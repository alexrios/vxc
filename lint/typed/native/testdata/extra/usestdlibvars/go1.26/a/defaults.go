package a

import (
	"net/http"
	"time"
)

func defaultsOn(w http.ResponseWriter) {
	_, _ = http.NewRequest("GET", "/", nil)
	http.Error(w, "gone", 404)
	switch 200 {
	case http.StatusOK:
	}
}

func defaultsOff(h http.Handler) string {
	http.Handle("/_goRPC_", h)
	_ = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	return time.Now().Format("2006-01-02")
}
