// Package chat contains the WebSocket chat logic: the central Hub and the
// per-connection Client pumps.
package chat

import (
	"log"
	"net/http"

	"github.com/gorilla/websocket"
)

// DefaultRoom is where clients land if they don't specify ?room=.
const DefaultRoom = "general"

// upgrader turns a normal HTTP request into a WebSocket connection.
// CheckOrigin allows any origin: fine for local development, must be
// restricted in production (otherwise any website could open a socket
// to our server from a victim's browser — CSWSH attack).
var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// ServeWS is the HTTP handler for the /ws endpoint. The room is chosen via
// the query string, e.g. ws://localhost:8080/ws?room=calcio
// It upgrades the connection and wires the new client into the hub.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("upgrade error: %v", err)
		return // Upgrade already wrote an HTTP error response
	}

	// Read the room from the query string; fall back to DefaultRoom.
	room := r.URL.Query().Get("room")
	if room == "" {
		room = DefaultRoom
	}

	client := &Client{
		hub:  h,
		conn: conn,
		room: room,
		send: make(chan []byte, sendBufferSize),
	}

	// Register with the hub (the hub's Run goroutine owns the rooms).
	h.register <- client

	// Start the two pumps. Each connection is fully served by its own pair
	// of goroutines, so one client never blocks the others.
	go client.writePump()
	go client.readPump()
}
