# realtime-chat

A real-time chat server written in Go: WebSocket connections, rooms, message
fan-out, and (roadmap) multi-server scaling via Redis pub/sub.

Built as a learning project / portfolio piece. Each milestone is documented in
`docs/DECISIONS.md`.

## Current status: Milestone 3

Central **Hub** with channel-based fan-out plus **rooms**: connect with
`ws://localhost:8080/ws?room=<name>` and messages are routed only to the
members of the same room. Slow consumers are dropped instead of blocking others.

## Architecture

```
client ──HTTP GET /ws?room=X──▶ cmd/server/main.go (mux)
                                    │ upgrade (gorilla/websocket)
                                    ▼
                 internal/chat/  Hub (one goroutine, owns rooms map)
                    ▲    │  register / unregister / broadcast{room,data}
        readPump ──┘    ▼
              per-client: send chan ──▶ writePump ──▶ conn
```

- `cmd/server/main.go` — entrypoint: HTTP server, routing, starts `hub.Run()`.
- `internal/chat/hub.go` — the Hub: single-goroutine event loop (`select` over
  channels), rooms map, per-room fan-out with non-blocking sends.
- `internal/chat/client.go` — per-connection `readPump`/`writePump` goroutines.
- `internal/chat/server.go` — `/ws` WebSocket upgrade handler, `?room=` parsing.
- `internal/chat/server_test.go` — end-to-end tests with `httptest`, incl. room
  isolation; run with `go test -race ./...`.

## Run

```sh
go run ./cmd/server
# server listens on :8080, WebSocket endpoint: ws://localhost:8080/ws
```

## Test

```sh
go test ./...
```

## Tech decisions

See [docs/DECISIONS.md](docs/DECISIONS.md).
