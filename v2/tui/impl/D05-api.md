# D05 — api transport

Package: `tui/api` · Builds on: nothing · Port from: `tui/api.go` (nearly verbatim)

HTTP client + all wire types. Boring on purpose.

## API

```go
type Card struct { ID, Key string; Duration, TmpScore int }
type Player struct { Hand, Board []Card; Score int /* + fields legacy has */ }
type GameState struct { Phase string; CurrentTurn, Turn, Winner int; Player [2]Player }
type Event struct { Type string; Player int; CardID, Detail string }
type Action struct { Player int; Type string; Payload map[string]any }
type ReplayResp struct { Seq int64; State *GameState; Events []Event }

type Client struct { /* base URL + http client */ }
func NewClient(base string) *Client
func (c *Client) Quickstart() (gid string, err error)
func (c *Client) State(gid string) (*ReplayResp, error)
func (c *Client) Do(gid string, a Action) (*ReplayResp, error)   // legacy Action()
```

Port the JSON field tags and endpoint paths EXACTLY from legacy `api.go` —
the server is untouched. `cardColor`/`Color` UI helpers do NOT move here
(they went to carddb in D04).

## Rules

1. Transport only: no retries, no backoff, no UI concepts.
2. Types carry no methods except trivial accessors if legacy had them.
3. Keep legacy `Action()` name as deprecated alias if other legacy code still
   calls it during migration; delete at D16 flip.

## Tests

- `httptest` server stub returning fixture JSON for each endpoint; assert
  typed decode + error paths (404, bad JSON).
- `TestDoEncodesAction`: capture request body; assert `player`, `type`,
  `payload` fields round-trip, including `hand_order` present/absent.

## Done when

`go test ./api/` green; legacy tui package still compiles untouched.
