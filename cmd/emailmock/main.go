// Command emailmock is a minimal development-only HTTP email service.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
)

func main() {
	address := os.Getenv("EMAIL_MOCK_ADDRESS")
	if address == "" {
		address = ":8090"
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/send", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		var message struct {
			Email    string `json:"email"`
			TeamName string `json:"team_name"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&message) != nil || message.Email == "" || message.TeamName == "" {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	log.Printf("email mock listening on %s", address)
	log.Fatal(http.ListenAndServe(address, mux))
}
