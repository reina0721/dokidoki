package codec

import (
	"encoding/json"
	"net/http"
)

func Write(w http.ResponseWriter, reply any) {
	w.Header().Set("Cache-Control", "no-store")
	Encode(w, reply)
}

func Encode(w http.ResponseWriter, reply any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(reply)
}
