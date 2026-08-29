package harness

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

// keyBytes maps a key name to the raw terminal bytes bubbletea's input reader
// expects. Plain characters pass through; a handful of specials are known.
func keyBytes(name string) string {
	switch name {
	case "enter":
		return "\r"
	case "tab":
		return "\t"
	case "esc":
		return "\x1b"
	case "backspace":
		return "\x7f"
	case "up":
		return "\x1b[A"
	case "down":
		return "\x1b[B"
	case "left":
		return "\x1b[D"
	case "right":
		return "\x1b[C"
	case "space":
		return " "
	}
	return name
}

// frameRecorder wraps the model and records every frame the program renders —
// tea calls View() after every message, so the last recorded frame is always
// the current screen. Recording from View() sidesteps parsing the renderer's
// differential escape stream (which overwrites in place and is not
// reconstructable from the last clear alone).
type frameRecorder struct {
	m tea.Model

	mu      sync.Mutex
	last    string
	frames  bytes.Buffer // every frame, for "was X ever rendered" checks
	frameNo int
}

func (f *frameRecorder) Init() tea.Cmd { return f.m.Init() }

func (f *frameRecorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	nm, cmd := f.m.Update(msg)
	f.m = nm
	return f, cmd
}

func (f *frameRecorder) View() string {
	s := f.m.View()
	f.mu.Lock()
	f.last = s
	f.frames.WriteString(s)
	f.frames.WriteByte(0) // frame separator (frames are plain text, never contain NUL)
	f.frameNo++
	f.mu.Unlock()
	return s
}

// screen returns the most recently rendered frame.
func (f *frameRecorder) screen() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.last
}

// allFrames returns every frame rendered so far.
func (f *frameRecorder) allFrames() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.frames.String()
}

// Driver runs a tea program against in-memory input/output, like a virtual
// terminal. It is the shared harness for both the -uitest protocol and the
// automated E2E test, so the agent and the test suite exercise the exact same
// app code path.
type Driver struct {
	in   *lockedBuffer
	out  *lockedBuffer
	rec  *frameRecorder
	prog *tea.Program
	done chan struct{}
}

// lockedBuffer is a mutex-guarded bytes.Buffer. When empty, Read returns
// 0, nil — the same non-blocking behavior as the bytes.Buffer that teatest
// feeds to tea.WithInput — so the input reader polls instead of blocking and
// the program can always be canceled cleanly.
type lockedBuffer struct {
	mu sync.Mutex
	b  *bytes.Buffer
}

func newLockedBuffer() *lockedBuffer { return &lockedBuffer{b: bytes.NewBuffer(nil)} }

func (l *lockedBuffer) Read(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.b.Len() == 0 {
		// Return 0, nil (not io.EOF) so the program's input reader keeps
		// polling instead of shutting down on first empty read. tea would
		// otherwise exit its reader goroutine at startup and lose every later
		// keypress.
		return 0, nil
	}
	return l.b.Read(p)
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	n, err := l.b.Write(p)
	l.mu.Unlock()
	return n, err
}

// NewDriver starts the program on virtual buffers of w×h cells.
func NewDriver(m tea.Model, w, h int) *Driver {
	rec := &frameRecorder{m: m}
	d := &Driver{
		in:   newLockedBuffer(),
		out:  newLockedBuffer(),
		rec:  rec,
		done: make(chan struct{}),
	}
	d.prog = tea.NewProgram(
		rec,
		tea.WithInput(d.in),
		tea.WithOutput(d.out),
		tea.WithoutSignals(),
		tea.WithAltScreen(),
	)
	go func() {
		defer close(d.done)
		d.prog.Run() //nolint: errcheck — program exits on quit/kill
	}()
	d.prog.Send(tea.WindowSizeMsg{Width: w, Height: h})
	return d
}

// Keys sends keypresses one at a time with a short gap between them (see
// keyBytes for names). A single burst write of plain characters (e.g. "12\r")
// is parsed by bubbletea's input reader as ONE multi-rune KeyMsg, so "1" and
// "2" would coalesce and every digit key would silently no-op. Per-key writes
// keep each keypress its own message.
func (d *Driver) Keys(keys ...string) {
	for _, k := range keys {
		d.in.Write([]byte(keyBytes(k))) //nolint:errcheck
		time.Sleep(10 * time.Millisecond)
	}
}

// Screen returns the current rendered screen, ANSI-stripped.
func (d *Driver) Screen() string {
	return ansi.Strip(d.rec.screen())
}

// AllFrames returns every frame rendered so far, ANSI-stripped.
func (d *Driver) AllFrames() string {
	return ansi.Strip(d.rec.allFrames())
}

// Wait blocks until the rendered screen contains substr, or the timeout
// elapses. Returns the final screen either way.
func (d *Driver) Wait(substr string, timeout time.Duration) (bool, string) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if s := d.Screen(); strings.Contains(s, substr) {
			return true, s
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false, d.Screen()
}

// Prog returns the underlying tea.Program for sending custom messages.
func (d *Driver) Prog() *tea.Program {
	return d.prog
}

// Kill tears the program down (test cleanup).
func (d *Driver) Kill() {
	d.prog.Kill()
	<-d.done
}

// RunUITest drives the app from stdin, printing a screen echo after each
// command. Exits 0 on a clean quit, 1 if any wait timed out or assert failed.
func RunUITest(m tea.Model, w, h int) int {
	d := NewDriver(m, w, h)
	defer d.Kill()

	failed := false
	printScreen := func(label string) {
		fmt.Printf("── %s ──\n%s\n", label, d.Screen())
	}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		switch fields[0] {
		case "keys":
			d.Keys(fields[1:]...)
		case "wait":
			to := 10 * time.Second
			if len(fields) > 1 {
				if fl, err := strconv.ParseFloat(fields[1], 64); err == nil {
					to = time.Duration(fl * float64(time.Second))
				}
			}
			needle := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			if len(fields) > 1 {
				needle = strings.TrimSpace(needle[len(fields[1]):])
			}
			if ok, s := d.Wait(needle, to); !ok {
				fmt.Printf("── wait timed out (%q) ──\n%s\n", needle, s)
				failed = true
				continue
			}
		case "sleep":
			if len(fields) > 1 {
				if fl, err := strconv.ParseFloat(fields[1], 64); err == nil {
					time.Sleep(time.Duration(fl * float64(time.Second)))
				}
			}
		case "assert":
			needle := strings.TrimSpace(strings.TrimPrefix(line, fields[0]))
			if !strings.Contains(d.Screen(), needle) {
				fmt.Printf("── assert FAILED (missing %q) ──\n%s\n", needle, d.Screen())
				failed = true
				continue
			}
			fmt.Printf("── assert ok (%q) ──\n", needle)
			continue // no double screen echo
		case "dump":
			if len(fields) < 2 {
				fmt.Println("── dump needs a path ──")
				failed = true
				continue
			}
			if err := os.WriteFile(fields[1], []byte(d.Screen()), 0o644); err != nil {
				fmt.Printf("── dump failed: %v ──\n", err)
				failed = true
				continue
			}
			fmt.Printf("── dumped %s ──\n", fields[1])
			continue // no double screen echo
		case "screen":
			// echoed below
		case "quit", "q":
			printScreen("final")
			if failed {
				fmt.Println("=== uitest: FAILURES ===")
				return 1
			}
			fmt.Println("=== uitest: ok ===")
			return 0
		default:
			fmt.Printf("── unknown command %q ──\n", fields[0])
			failed = true
		}
		printScreen("screen")
	}
	if failed {
		return 1
	}
	return 0
}