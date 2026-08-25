# D16 — app pump + wiring

Package: `tui` (root) · Builds on: ALL · Port from: `tui/model.go` (`Init`, `Update` msg cases, `applyResp`, tick/bot plumbing), `tui/main.go`

The composition root. CONTRACT.md Part 3 is the literal spec — copy its
pseudocode shapes.

## API

```go
type serverDone struct {
    resp *api.ReplayResp
    err  error
}
type Mover func(g *api.GameState) (player int, a *api.Action)

type App struct {
    client  *api.Client
    gameID  string
    me, bot int
    world   *api.GameState
    events  []api.Event
    cursor  int
    sent    [2]bool
    mover   Mover
    layout  *Layout
    keys    *Keyboard
    hand    *panel.Hand      // concrete refs for the lens + nothing else
    info    *panel.Info
    spectate bool
    width   int
    started bool
    startErr error
    toast   string
}

func NewApp(client *api.Client, me int) *App        // wiring per CONTRACT Part 3
func NewSpectator(client *api.Client) *App          // -game attach config

func (app *App) Init() tea.Cmd                      // quickstart or State fetch → serverDone{resp}
func (app *App) Update(tea.Msg) (tea.Model, tea.Cmd)
func (app *App) View() string
```

(`Init/Update/View` signatures make App a `tea.Model` directly.)

## Rules — pinned behaviors

1. **Four Update cases** exactly as CONTRACT litmus: WindowSizeMsg,
   tickMsg (`tea.Batch(nextTick(), app.poll())`), serverDone, KeyMsg.
2. KeyMsg order fixed: quit → transport (`,`/`.` = scrub ±1 clamped [0,len])
   → Jump → delegate. Delegate's non-nil action goes through send.
3. `merge`: dedupe-slice by prefix (`r.Events[len(app.events):]` then
   Dedupe), swap world, append, cursor catch-up rule, unzoom check,
   started=true. NOTHING else.
4. `send(who, a)`: per-player door; stamp Player=who; dispatch Do; result →
   serverDone{err}.
5. serverDone handler: reopen doors FIRST, toast non-suppressed errors
   (suppress "not your turn"/"game is over" substrings), merge resp payloads,
   then mover decides on fresh truth through its own door.
6. Poll cmd: client.State(gameID) → serverDone{resp}. Tick interval 100ms.
7. Spectate mode: mover configured to act for whichever side CurrentTurn
   names; human keys still work (both doors open).
8. View assembly per litmus: Header + Place(map with AnimStrip slotted into
   Details) + help line ("q quit  , . replay" + focused help) + toast.
9. Nil-world guards everywhere pre-first-merge; connecting screen when
   !started; startErr screen on setup failure.

## Tests

- Fake server via httptest fixture: scripted responses per call sequence.
- `TestMergeOrder`: one merge from a fixture resp → assert world swapped,
  events appended once, cursor==len, started set.
- `TestCursorScrubHold`: scrub back 2, merge arrives → cursor unchanged;
  press "." twice → live again and next merge advances.
- `TestDoorPerPlayer`: bot action in flight does not drop human enter (assert
  second HTTP hit happens after ack lands).
- `TestSuppressedToast`: 409-ish "not your turn" sets no toast; other errors do.
- `TestTransportKeysMoveCursorOnly`: `,` never reaches keyboard/panels.
- Golden smoke: full Update+View cycle renders non-empty, contains header +
  three regions.

## Done when

Whole package suite green AND legacy path can be deleted (flip main.go),
e2e_test.go adapted in D17 passes.
