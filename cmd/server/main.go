// Command server runs the realtime-chat HTTP/WebSocket server.
package main

import (
	"log"
	"net/http"

	"github.com/davide/realtime-chat/internal/chat"
)

func main() {
	hub := chat.NewHub()

	// The hub's event loop runs in its own goroutine for the whole life of
	// the program: it owns the client set and processes register /
	// unregister / broadcast events.
	go hub.Run()

	// mux is the router: it matches the request path to a handler.
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", hub.ServeWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	addr := ":8080"
	log.Printf("realtime-chat listening on %s (ws endpoint: ws://localhost%s/ws)", addr, addr)

	// ListenAndServe starts the server and blocks forever (or until an
	// error). It spawns a goroutine per HTTP request automatically.
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
