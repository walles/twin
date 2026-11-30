// Telling mouse wheel and trackpad scrolling apart from arrow key presses,
// without mouse tracking.
//
// Mouse tracking makes the terminal report scrolling as mouse events, but it
// also stops people from selecting text with the mouse. So twin leaves it off
// where it can, and turns on Alternate Scroll Mode (1007) instead. With that,
// the terminal turns scrolling into arrow key sequences. In most terminals,
// those look exactly like real arrow key presses.
//
// The kitty keyboard protocol is a newer way for terminals to report keys,
// with more detail than the traditional ("legacy") encoding, like key release
// events. Twin turns it on where the terminal supports it, see keys-kitty.go.
// With it on, Ghostty and WezTerm send real arrow key presses in the protocol's
// own form, like "\x1b[1;1:1B" for Down, but still send scrolling as plain
// legacy arrows, like "\x1b[B". So once a press in the protocol's form has
// arrived, plain arrows can be reported as scrolling.
//
// Other terminals with the kitty keyboard protocol, like iTerm2 and kitty,
// send presses as plain arrows too. They never send a press in the protocol's
// form, so plain arrows stay arrow keys there.
//
// The protocol doesn't say how scrolling should be sent, so this relies on how
// Ghostty and WezTerm happen to work. If a plain arrow reported as scrolling
// gets a key release event, it was a real key press after all, and plain
// arrows are arrow keys for the rest of the session. A release of an arrow
// that was pressed in the protocol's form, like when scrolling while holding
// an arrow key, doesn't count.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/
// Ref: terminal-probe/results.md

package twin

import (
	"fmt"
	"regexp"
	"strings"
)

// What plain CSI arrows ("\x1b[B") mean, as learned from the input so far
type plainArrowsMeaning int

const (
	// Arrow keys, like in legacy mode. Where every session starts.
	plainArrowsAreKeys plainArrowsMeaning = iota

	// Mouse wheel scrolling, since arrow key presses arrive in the kitty
	// keyboard protocol form
	plainArrowsAreScrolling

	// Arrow keys, since a plain arrow got a release event. Never changes again.
	plainArrowsAreKeysForGood
)

// With Alternate Scroll Mode (1007) and the kitty keyboard protocol, Ghostty and
// WezTerm send scrolling as plain arrows, and arrow key presses with a modifier
// parameter. Other terminals, like iTerm2 and kitty, send presses as plain
// arrows too.
//
// Ref: terminal-probe/results.md
var csiArrowToMouseWheel = map[string]MouseButtonMask{
	"\x1b[A": MouseWheelUp,
	"\x1b[B": MouseWheelDown,
	"\x1b[C": MouseWheelRight,
	"\x1b[D": MouseWheelLeft,
}

// An arrow without modifiers, in the kitty keyboard protocol form with a
// modifier parameter, like "\x1b[1;1:1B" from Ghostty or "\x1b[1;1B" from
// WezTerm. Legacy mode never sends this.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/#event-types
var kittyUnmodifiedArrowRegex = regexp.MustCompile(`^\x1b\[1;1(?::(?P<eventType>[0-9]+))?(?P<final>[ABCD])`)

var (
	kittyUnmodifiedArrowEventTypeGroup = kittyUnmodifiedArrowRegex.SubexpIndex("eventType")
	kittyUnmodifiedArrowFinalGroup     = kittyUnmodifiedArrowRegex.SubexpIndex("final")
)

// Tells mouse wheel scrolling from arrow keys in terminals where the encoding
// differs. Must be called with every bit of input, in order, before it's
// parsed.
//
// If input starts with a plain arrow that means scrolling, returns its mouse
// wheel event and the rest of input. Otherwise returns found=false, and input
// should be parsed as usual.
func (screen *terminalScreen) consumeArrowScrolling(input string) (event *Event, remainder string, found bool) {
	if !screen.kittyKeyboard.Load() {
		// Kitty form arrows can only come from the kitty keyboard protocol.
		// Without it, plain arrows are arrow keys or legacy scrolling.
		return nil, input, false
	}

	if match := kittyUnmodifiedArrowRegex.FindStringSubmatch(input); match != nil {
		screen.learnFromKittyArrow(match[kittyUnmodifiedArrowEventTypeGroup], match[kittyUnmodifiedArrowFinalGroup][0], match[0])
		return nil, input, false
	}

	for plainArrow, buttons := range csiArrowToMouseWheel {
		if !strings.HasPrefix(input, plainArrow) {
			continue
		}

		if screen.plainArrows != plainArrowsAreScrolling {
			return nil, input, false
		}

		var event Event = EventMouse{Buttons: buttons}
		return &event, strings.TrimPrefix(input, plainArrow), true
	}

	return nil, input, false
}

// Update screen.plainArrows from an unmodified kitty form arrow.
//
// eventType is "" for a press without an event type. final is the arrow's
// final byte, 'A' to 'D'. sequence is the whole arrow, for logging.
func (screen *terminalScreen) learnFromKittyArrow(eventType string, final byte, sequence string) {
	if screen.plainArrows == plainArrowsAreKeysForGood {
		return
	}

	held := &screen.heldArrows[final-'A']
	switch eventType {
	case "", "1":
		// A press in the kitty form, so plain arrows aren't presses
		*held = true
		if screen.plainArrows == plainArrowsAreKeys {
			log.Debug("Got a kitty form arrow key press, reporting plain arrows as mouse wheel scrolling from now on")
			screen.plainArrows = plainArrowsAreScrolling
		}

	case "3":
		wasHeld := *held
		*held = false
		if wasHeld {
			// The release of a kitty form press
			return
		}

		if screen.plainArrows != plainArrowsAreScrolling {
			return
		}

		// The press of this release wasn't in the kitty form, so it was a
		// plain arrow, which we reported as scrolling
		log.Info(fmt.Sprint("Got a release after a plain arrow reported as scrolling, reporting plain arrows as arrow keys from now on: ", humanizeLowASCII(sequence)))
		screen.plainArrows = plainArrowsAreKeysForGood
	}
}
