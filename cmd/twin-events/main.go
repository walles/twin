// Command twin-events shows the most recent twin events and log messages, for
// testing how twin behaves in different terminals.
//
// This is a development tool, not a stable interface. Its name, location,
// flags and output may change at any time.
//
// Run it with:
//
//	go run ./cmd/twin-events
//
// Press Ctrl-C or q to exit. All other input is shown as events. q works even
// if a twin change breaks Ctrl-C.
package main

import (
	"flag"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/walles/twin"
)

var keyCodeNames = map[twin.KeyCode]string{
	twin.KeyEscape:    "KeyEscape",
	twin.KeyEnter:     "KeyEnter",
	twin.KeyBackspace: "KeyBackspace",
	twin.KeyDelete:    "KeyDelete",
	twin.KeyUp:        "KeyUp",
	twin.KeyDown:      "KeyDown",
	twin.KeyRight:     "KeyRight",
	twin.KeyLeft:      "KeyLeft",
	twin.KeyAltUp:     "KeyAltUp",
	twin.KeyAltDown:   "KeyAltDown",
	twin.KeyAltRight:  "KeyAltRight",
	twin.KeyAltLeft:   "KeyAltLeft",
	twin.KeyHome:      "KeyHome",
	twin.KeyEnd:       "KeyEnd",
	twin.KeyPgUp:      "KeyPgUp",
	twin.KeyPgDown:    "KeyPgDown",
}

// Keep more lines than any reasonable terminal height
const maxLines = 1000

type line struct {
	time time.Time
	text string
}

// history holds both events and log messages. Log messages arrive on twin's
// goroutines, events on the main one.
type history struct {
	lock    sync.Mutex
	lines   []line
	changed chan struct{}
}

func (h *history) add(text string) {
	h.lock.Lock()
	h.lines = append(h.lines, line{time: time.Now(), text: text})
	if len(h.lines) > maxLines {
		h.lines = h.lines[len(h.lines)-maxLines:]
	}
	h.lock.Unlock()

	select {
	case h.changed <- struct{}{}:
	default:
		// A redraw is already pending
	}
}

func (h *history) snapshot() []line {
	h.lock.Lock()
	defer h.lock.Unlock()
	return append([]line(nil), h.lines...)
}

type historyLogger struct {
	history *history
}

func (l historyLogger) Debug(message string) { l.history.add("log DEBUG: " + message) }
func (l historyLogger) Info(message string)  { l.history.add("log INFO: " + message) }
func (l historyLogger) Error(message string) { l.history.add("log ERROR: " + message) }

func main() {
	mouseModeName := flag.String("mousemode", "auto", "auto, select or scroll")
	flag.Parse()

	mouseModes := map[string]twin.MouseMode{
		"auto":   twin.MouseModeAuto,
		"select": twin.MouseModeSelect,
		"scroll": twin.MouseModeScroll,
	}
	mouseMode, ok := mouseModes[*mouseModeName]
	if !ok {
		fmt.Fprintf(os.Stderr, "Unknown mouse mode %q, try auto, select or scroll\n", *mouseModeName)
		os.Exit(1)
	}

	history := &history{changed: make(chan struct{}, 1)}
	screen, err := twin.NewScreen(twin.Options{
		MouseMode: mouseMode,
		Logger:    historyLogger{history: history},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer screen.Close()

	header := fmt.Sprintf("twin-events, mouse mode %s. Ctrl-C or q exits.", *mouseModeName)
	draw(screen, header, history.snapshot())

	for {
		select {
		case event := <-screen.Events():
			switch event := event.(type) {
			case twin.EventExit:
				return
			case twin.EventRune:
				if event.Rune == '\x03' || event.Rune == 'q' {
					return
				}
			}
			history.add(describe(event))

		case <-history.changed:
		}

		draw(screen, header, history.snapshot())
	}
}

func describe(event twin.Event) string {
	switch event := event.(type) {
	case twin.EventRune:
		return fmt.Sprintf("EventRune %q", event.Rune)
	case twin.EventKeyCode:
		name, ok := keyCodeNames[event.KeyCode]
		if !ok {
			name = fmt.Sprint("KeyCode ", event.KeyCode)
		}
		return "EventKeyCode " + name
	case twin.EventMouse:
		return describeMouse(event)
	case twin.EventResize:
		return "EventResize"
	default:
		return fmt.Sprintf("%T %+v", event, event)
	}
}

func describeMouse(event twin.EventMouse) string {
	text := "EventMouse"
	names := []struct {
		mask twin.MouseButtonMask
		name string
	}{
		{twin.MouseWheelUp, "WheelUp"},
		{twin.MouseWheelDown, "WheelDown"},
		{twin.MouseWheelLeft, "WheelLeft"},
		{twin.MouseWheelRight, "WheelRight"},
	}

	remaining := event.Buttons
	for _, n := range names {
		if remaining&n.mask != 0 {
			text += " " + n.name
			remaining &^= n.mask
		}
	}
	if remaining != 0 {
		text += fmt.Sprintf(" 0x%x", uint16(remaining))
	}
	return text
}

// draw shows the header on the first row and the newest lines below it,
// newest at the bottom. Each line shows the time since the line before it,
// useful for telling bursts (like mouse wheel arrow emulation) from separate
// key presses.
func draw(screen twin.Screen, header string, lines []line) {
	screen.Clear()
	width, height := screen.Size()

	headerStyle := twin.StyleDefault.WithAttr(twin.AttrReverse)
	column := drawText(screen, 0, 0, header, headerStyle)
	for ; column < width; column++ {
		screen.SetCell(column, 0, twin.StyledRune{Rune: ' ', Style: headerStyle})
	}

	rows := height - 1
	first := max(len(lines)-rows, 0)
	dimStyle := twin.StyleDefault.WithAttr(twin.AttrDim)
	for i := first; i < len(lines); i++ {
		row := 1 + i - first
		timestamp := lines[i].time.Format("15:04:05.000")
		delta := "           "
		if i > 0 {
			delta = fmt.Sprintf("%+10.1fms", float64(lines[i].time.Sub(lines[i-1].time).Microseconds())/1000)
		}
		column := drawText(screen, 0, row, timestamp+" "+delta+" ", dimStyle)
		drawText(screen, column, row, lines[i].text, twin.StyleDefault)
	}

	screen.Show()
}

func drawText(screen twin.Screen, column int, row int, text string, style twin.Style) int {
	for _, r := range text {
		column += screen.SetCell(column, row, twin.StyledRune{Rune: r, Style: style})
	}
	return column
}
