package chat

import (
	"github.com/gorilla/websocket"
)

// sendBufferSize is how many messages can queue up for one client before
// the hub considers it too slow and drops it.
const sendBufferSize = 256

// Client is one connected user: the WebSocket connection, the room it is
// in, and a buffered channel of messages waiting to be written to it.
type Client struct {
	hub  *Hub
	conn *websocket.Conn
	room string     // which room this client is chatting in
	send chan []byte // buffered outbound queue
}

// readPump reads messages FROM the client and forwards them to the hub,
// tagged with the client's room so the hub can route them.
// It is the only goroutine that reads from conn.
func (c *Client) readPump() {
	defer func() {
		// Whatever happens (error, disconnect), tell the hub to remove us
		// and close the socket.
		c.hub.unregister <- c
		c.conn.Close()
	}()
	for {
		// ReadMessage blocks until a full message arrives.
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			return // connection closed or broken: exit, defer cleans up
		}
		c.hub.broadcast <- Message{room: c.room, data: msg}
	}
}

// writePump writes messages TO the client. It is the ONLY goroutine that
// writes to conn (gorilla panics on concurrent writes), which is why all
// writes go through the c.send channel first.
func (c *Client) writePump() {
	defer c.conn.Close()
	for msg := range c.send {
		if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return // write failed: connection is dead
		}
	}
	// c.send was closed by the hub: the range loop ends and we close conn.
}
