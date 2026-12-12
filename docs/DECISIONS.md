# DECISIONS — architecture and technical choices log

Each milestone records here what was chosen and why. This file is the
"interview prep" part of the project.

## M1 — Repo setup & minimal WebSocket server

### WebSocket library: `github.com/gorilla/websocket`
- **Why**: the de-facto standard in the Go ecosystem, very readable API
  (`Upgrader`, `ReadMessage`/`WriteMessage`), huge community, stable.
- **Trade-off**: the project is in maintenance mode since late 2024 (security
  fixes only). The modern alternative is `coder/websocket` (ex-nhooyr). For a
  learning project gorilla is still the clearest to read; swapping later is a
  one-file change because we isolate it behind our own handler.
- **Why not stdlib**: Go's standard library intentionally does not include
  WebSocket; the handshake + framing logic is non-trivial and battle-tested
  libraries exist.

### Project layout: `cmd/server` + `internal/chat`
- **Why**: idiomatic Go project layout (https://github.com/golang-standards/project-layout).
  `cmd/` holds binaries, `internal/` hides implementation details so nothing
  outside the module can import them. Keeps `main.go` tiny and testable code
  in packages.

### Broadcast in M1: mutex-protected map of clients
- **Why**: simplest correct thing. gorilla/websocket panics on concurrent
  writes to the same connection, so writes are serialized with a mutex.
- **Trade-off**: known limitation — a slow client blocks the broadcast loop.
  Fixed properly in M2 with the Hub pattern (one channel + per-client send
  goroutine), which is the idiomatic Go solution ("Do not communicate by
  sharing memory; instead, share memory by communicating").

### Tests from day one: `net/http/httptest` + gorilla `Dialer`
- **Why**: an end-to-end test that connects two real WebSocket clients through
  an in-memory server proves the feature works without manual browser testing.

## M2 — Hub pattern with channels

### Broadcast via Hub + channels instead of mutex
- **Problem with M1**: a mutex-serialized write loop means one slow client
  blocks the broadcast to everyone; also any goroutine writing to a shared
  websocket risks a concurrent-write panic.
- **Solution**: the idiomatic Go Hub pattern (popularized by gorilla's chat
  example): a single goroutine owns the client map and serves three channels
  (`register`, `unregister`, `broadcast`) via `select`. No mutex needed —
  ownership by one goroutine replaces locking ("share memory by
  communicating").
- **Trade-off**: slightly more moving parts, but each piece is simple and
  testable, and a slow client can never stall the fan-out.

### One `readPump` + one `writePump` per connection
- **Why**: gorilla/websocket allows at most one concurrent reader and one
  concurrent writer per connection. Splitting read/write into two goroutines,
  joined by a per-client buffered `send` channel (256 messages), guarantees
  exactly one writer.
- **Slow-consumer policy**: the hub sends to `c.send` non-blockingly
  (`select`/`default`); if the buffer is full the client is dropped. For a
  chat this is the right trade-off: a stale connection must not degrade
  the experience of everyone else.

### `sync/atomic` counter for client count
- **Why**: logging/tests need the client count from other goroutines without
  taking a lock; an atomic int is the cheapest correct tool.

## M3 — Rooms

### Room membership via `?room=` query parameter
- **Why**: zero extra protocol for now — the client picks its room in the URL
  (`ws://host/ws?room=calcio`), defaulting to `general`. Simple, testable with
  plain HTTP query strings, no handshake message needed yet (a structured
  join message arrives in M4 with the JSON protocol).
- **Trade-off**: the room is fixed for the lifetime of the connection; switching
  rooms = reconnect. Acceptable for now, revisited if needed.

### Hub stores `map[room]map[*Client]bool`
- **Why**: the hub already owns all client state in its single goroutine, so
  grouping by room there keeps everything race-free without new locks. The
  broadcast channel now carries `Message{room, data}` so routing needs no
  extra lookups.
- **Cleanup**: empty rooms are deleted on unregister so the map doesn't leak
  over time.

### Room isolation verified by test
- `TestRoomIsolation` connects clients to two rooms and asserts (with a read
  deadline) that a message in one room never reaches the other. Tests run with
  `go test -race ./...` to catch data races automatically.
