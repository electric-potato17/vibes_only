# D04 — carddb

Package: `tui/carddb` · Builds on: nothing · Port from: card loader in `tui` (`loadCards`, `cardData` map, `cardIcon`, `cardName`, `cardScore`, `cardColor` — locate via grep in `tui/*.go`)

Static metadata from `card_data.json`. Pure lookups; loaded once.

## API

```go
type Def struct {
    Name        string `json:"name"`
    Description string `json:"description"`
    Score       int    `json:"score"`
    Color       string `json:"color"`
}

// Load reads + parses the json into the package singleton. Fatal on error
// is acceptable (data ships with the binary's repo); return error for tests.
func Load(path string) error

func Name(k string) string        // missing → k itself
func Icon(k string) string        // missing → "❓"
func ScoreOf(k string) int        // missing → 0
func ColorOf(k string) string     // missing → ""
func Describe(k string) Def       // missing → zero Def with Name=k
```

The icon mapping (key → emoji) is a package-level literal table — port the
existing mapping verbatim.

## Rules

1. Every function must tolerate ANY key (tests use unknown keys).
2. No caching games, no mutation after load, no imports from tui/api.
3. `cardColor` logic from legacy api.go moves HERE (it is metadata, not transport).

## Tests

- `TestLoadRealFile`: load the repo's `v2/card_data.json`; farmer/knight have
  non-empty names.
- `TestUnknownKeyDefaults`: every accessor on `"nonexistent_key"` returns the
  documented fallback.
- `TestIconTable`: spot-check 3 known icons against legacy values.

## Done when

`go test ./carddb/` green; package imports nothing from tui.
