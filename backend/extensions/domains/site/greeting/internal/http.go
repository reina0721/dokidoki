package internal

import (
	"fmt"
	"net/http"
)

func Hello(w http.ResponseWriter, r *http.Request) {
	text := "Hello World"
	if values := r.URL.Query()["something"]; len(values) == 1 && values[0] == "Beautiful" {
		text = "Hello Beautiful World"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, text)
}
