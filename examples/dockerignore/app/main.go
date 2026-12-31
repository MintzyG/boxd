package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	http.HandleFunc("/secret", func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile("/secret.txt")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write(data)
	})
	fmt.Println("listening on :8080")
	http.ListenAndServe(":8080", nil)
}
