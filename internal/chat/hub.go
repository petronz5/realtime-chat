package chat

import (
	"log"
	"sync/atomic"
)

// Message is what travels on the hub's broadcast channel: the raw payload
// plus the room it belongs to, so the hub knows where to route it.
type Message struct {
	room string
	data []byte
}

// Hub is the brain of the chat: it owns the set of connected clients grouped
// by room, and routes messages to the members of the sender's room.
//
// IMPORTANT: the rooms map is only ever touched inside Run's single
// goroutine. Other goroutines talk to the hub exclusively through the
// register/unregister/broadcast channels — that is what makes the map safe
// without a mutex.
type Hub struct {
	rooms      map[string]map[*Client]bool // room name -> clients in it (owned by Run)
	broadcast  chan Message                 // messages to route to a room
	register   chan *Client                 // new client connected
	unregister chan *Client                 // client disconnected

	// clientCount / roomCount are atomic counters (safe from any goroutine
	// without a mutex); used for logging and tests.
	clientCount atomic.Int64
	roomCount   atomic.Int64
}

// NewHub creates a Hub with all channels ready.
func NewHub() *Hub {
	return &Hub{
		rooms:      make(map[string]map[*Client]bool),
		broadcast:  make(chan Message),
		register:   make(chan *Client),
		unregister: make(chan *Client),
	}
}

// Run is the hub's event loop. It must run in exactly ONE goroutine
// (started with `go hub.Run()`): it is the single owner of h.rooms.
func (h *Hub) Run() {
	for {
		select {
		case c := <-h.register:
			// A new client joined room c.room: create the room if needed and
			// add the client to it.
			if h.rooms[c.room] == nil {
				h.rooms[c.room] = make(map[*Client]bool)
				h.roomCount.Add(1)
			}
			h.rooms[c.room][c] = true
			h.clientCount.Add(1)
			log.Printf("client joined room %q (%d total clients)", c.room, h.ClientCount())

		case c := <-h.unregister:
			// A client left: remove it from its room and close its send
			// channel so its writePump terminates. If the room becomes
			// empty, delete it. The `ok` guard prevents closing the send
			// channel twice if the client was already dropped as slow.
			if _, ok := h.rooms[c.room][c]; ok {
				delete(h.rooms[c.room], c)
				close(c.send)
				h.clientCount.Add(-1)
				if len(h.rooms[c.room]) == 0 {
					delete(h.rooms, c.room)
					h.roomCount.Add(-1)
				}
				log.Printf("client left room %q (%d total clients)", c.room, h.ClientCount())
			}

		case msg := <-h.broadcast:
			// Route the message only to the members of msg.room. The inner
			// select is a NON-BLOCKING send: if a client's buffer is full
			// (slow consumer), we drop that client instead of blocking.
			for c := range h.rooms[msg.room] {
				select {
				case c.send <- msg.data:
				default:
					close(c.send)
					delete(h.rooms[msg.room], c)
					h.clientCount.Add(-1)
					log.Printf("dropped slow client in room %q (%d total clients)", msg.room, h.ClientCount())
				}
			}
		}
	}
}

// ClientCount reports how many clients are currently connected (all rooms).
func (h *Hub) ClientCount() int {
	return int(h.clientCount.Load())
}

// RoomCount reports how many rooms currently exist (used in tests/logging).
func (h *Hub) RoomCount() int {
	return int(h.roomCount.Load())
}
