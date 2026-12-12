package chat

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// testServer starts a real Hub + HTTP server in memory and returns the
// ws:// URL to connect to.
func testServer(t *testing.T) (*Hub, string) {
	t.Helper()
	hub := NewHub()
	go hub.Run()
	ts := httptest.NewServer(http.HandlerFunc(hub.ServeWS))
	t.Cleanup(ts.Close)
	return hub, "ws" + strings.TrimPrefix(ts.URL, "http")
}

// dial connects one WebSocket client to the test server.
func dial(t *testing.T, wsURL string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial error: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

// TestBroadcastToAllClients: two clients connect, A sends a message, B (and
// A itself) must receive it.
func TestBroadcastToAllClients(t *testing.T) {
	_, wsURL := testServer(t)

	clientA := dial(t, wsURL)
	clientB := dial(t, wsURL)

	want := "hello from A"
	if err := clientA.WriteMessage(websocket.TextMessage, []byte(want)); err != nil {
		t.Fatalf("write error: %v", err)
	}

	for i, c := range []*websocket.Conn{clientA, clientB} {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, got, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("client %d did not receive the message: %v", i, err)
		}
		if string(got) != want {
			t.Errorf("client %d: got %q, want %q", i, got, want)
		}
	}
}

// TestBroadcastToMultipleClients: with 3 clients, a message from one reaches
// the other two.
func TestBroadcastToMultipleClients(t *testing.T) {
	_, wsURL := testServer(t)

	sender := dial(t, wsURL)
	recv1 := dial(t, wsURL)
	recv2 := dial(t, wsURL)

	want := "fan-out test"
	if err := sender.WriteMessage(websocket.TextMessage, []byte(want)); err != nil {
		t.Fatalf("write error: %v", err)
	}

	for i, c := range []*websocket.Conn{recv1, recv2} {
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		_, got, err := c.ReadMessage()
		if err != nil {
			t.Fatalf("receiver %d did not get the message: %v", i, err)
		}
		if string(got) != want {
			t.Errorf("receiver %d: got %q, want %q", i, got, want)
		}
	}
}

// TestClientRemovedOnDisconnect: when a client disconnects it is removed
// from the hub (no leak of dead connections).
func TestClientRemovedOnDisconnect(t *testing.T) {
	hub, wsURL := testServer(t)

	conn := dial(t, wsURL)
	waitForClientCount(t, hub, 1)

	conn.Close()
	waitForClientCount(t, hub, 0)
}

// TestRoomIsolation: a message sent in room "alpha" reaches only clients in
// "alpha"; a client in room "beta" must NOT receive it.
func TestRoomIsolation(t *testing.T) {
	_, wsURL := testServer(t)

	inAlpha1 := dial(t, wsURL+"?room=alpha")
	inAlpha2 := dial(t, wsURL+"?room=alpha")
	inBeta := dial(t, wsURL+"?room=beta")

	want := "alpha only"
	if err := inAlpha1.WriteMessage(websocket.TextMessage, []byte(want)); err != nil {
		t.Fatalf("write error: %v", err)
	}

	// The other alpha client receives the message.
	inAlpha2.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, got, err := inAlpha2.ReadMessage()
	if err != nil {
		t.Fatalf("alpha client did not receive the message: %v", err)
	}
	if string(got) != want {
		t.Errorf("got %q, want %q", got, want)
	}

	// The beta client must receive NOTHING: a read with a short deadline
	// has to time out.
	inBeta.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, _, err := inBeta.ReadMessage(); err == nil {
		t.Error("beta client received a message from another room: rooms are not isolated")
	}
}

// waitForClientCount polls until the hub reports n clients (or times out).
func waitForClientCount(t *testing.T, h *Hub, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if h.ClientCount() == n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d clients, got %d", n, h.ClientCount())
}
