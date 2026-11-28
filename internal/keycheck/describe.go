// Package keycheck holds what the twin development tools and the recording
// replay test share: event descriptions, the steps twin-record walks through,
// and the recording file format.
package keycheck

import (
	"fmt"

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

// Describe returns a one line description of event, like "EventKeyCode
// KeyDown" or "EventRune 'a'". Equal events get equal descriptions.
func Describe(event twin.Event) string {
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
