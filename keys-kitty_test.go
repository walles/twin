package twin

import (
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

// Assert that the sequence is consumed without any event being reported
func assertSilentlyConsumed(t *testing.T, sequence string) {
	t.Helper()
	event, remainder, incomplete := consumeEncodedEvent(sequence + "q")

	message := strings.ReplaceAll(sequence, "\x1b", "ESC")
	assert.Assert(t, event == nil, "Input: %s Result: %#v", message, event)
	assert.Equal(t, remainder, "q", message)
	assert.Assert(t, !incomplete, message)
}

// Key presses and repeats with the kitty keyboard protocol flags 3 should give
// the same events as the same keys in legacy mode.
//
// Ref: terminal-probe/results.md
func TestConsumeEncodedEventKittyKeys(t *testing.T) {
	// Escape: Ghostty, Contour, kitty, iTerm2
	assertEncode(t, "\x1b[27u", EventKeyCode{KeyCode: KeyEscape}, "")
	assertEncode(t, "\x1b[27;1:2u", EventKeyCode{KeyCode: KeyEscape}, "")

	// Ctrl keys
	assertEncode(t, "\x1b[99;5u", EventRune{Rune: '\x03'}, "")  // Ctrl-C
	assertEncode(t, "\x1b[98;5u", EventRune{Rune: '\x02'}, "")  // Ctrl-B
	assertEncode(t, "\x1b[122;5u", EventRune{Rune: '\x1a'}, "") // Ctrl-Z, suspends us
	assertEncode(t, "\x1b[98;5:2u", EventRune{Rune: '\x02'}, "")
	assertEncode(t, "\x1b[32;5u", EventRune{Rune: '\x00'}, "") // Ctrl-Space
	assertEncode(t, "\x1b[91;5u", EventKeyCode{KeyCode: KeyEscape}, "")

	// Shift doesn't change Ctrl-letter in legacy mode. Terminals report the
	// unshifted key, but accept the shifted one too.
	assertEncode(t, "\x1b[99;6u", EventRune{Rune: '\x03'}, "")   // Ctrl-Shift-C
	assertEncode(t, "\x1b[122;6u", EventRune{Rune: '\x1a'}, "")  // Ctrl-Shift-Z
	assertEncode(t, "\x1b[67;6u", EventRune{Rune: '\x03'}, "")   // Ctrl-Shift-C
	assertEncode(t, "\x1b[99;70u", EventRune{Rune: '\x03'}, "")  // Ctrl-Shift-C with Caps Lock
	assertEncode(t, "\x1b[99;6:2u", EventRune{Rune: '\x03'}, "") // Ctrl-Shift-C repeat

	// Non-Latin layouts, here Ukrainian. Terminals report the key in the
	// current layout first, and the base layout key last. Legacy mode sends
	// the same control characters as for the base layout key.
	assertEncode(t, "\x1b[1089::99;5u", EventRune{Rune: '\x03'}, "")     // Ctrl-С, Ctrl-C
	assertEncode(t, "\x1b[1103::122;5u", EventRune{Rune: '\x1a'}, "")    // Ctrl-Я, Ctrl-Z
	assertEncode(t, "\x1b[1089:1057:99;6u", EventRune{Rune: '\x03'}, "") // Ctrl-Shift-С
	assertEncode(t, "\x1b[1089::99;5:2u", EventRune{Rune: '\x03'}, "")   // Ctrl-С repeat

	// Latin layouts other than QWERTY. The base layout key is the physical key
	// on a US QWERTY keyboard, but legacy mode sends the control character for
	// the letter on the key.
	assertEncode(t, "\x1b[99::105;5u", EventRune{Rune: '\x03'}, "")   // Dvorak Ctrl-C, on the I key
	assertEncode(t, "\x1b[99:67:105;6u", EventRune{Rune: '\x03'}, "") // Dvorak Ctrl-Shift-C
	assertEncode(t, "\x1b[119::122;5u", EventRune{Rune: '\x17'}, "")  // AZERTY Ctrl-W, on the Z key

	// Lock keys aren't reported in legacy mode
	assertEncode(t, "\x1b[99;69u", EventRune{Rune: '\x03'}, "")  // Ctrl-C with Caps Lock
	assertEncode(t, "\x1b[99;133u", EventRune{Rune: '\x03'}, "") // Ctrl-C with Num Lock

	// Shift doesn't change these in legacy mode
	assertEncode(t, "\x1b[13;2u", EventKeyCode{KeyCode: KeyEnter}, "")
	assertEncode(t, "\x1b[127;2u", EventKeyCode{KeyCode: KeyBackspace}, "")

	// Arrows. Ghostty sends presses with an explicit event type. WezTerm sends
	// presses and repeats without one.
	assertEncode(t, "\x1b[1;1:1B", EventKeyCode{KeyCode: KeyDown}, "")
	assertEncode(t, "\x1b[1;1:2B", EventKeyCode{KeyCode: KeyDown}, "")
	assertEncode(t, "\x1b[1;1A", EventKeyCode{KeyCode: KeyUp}, "")
	assertEncode(t, "\x1b[1;1:2C", EventKeyCode{KeyCode: KeyRight}, "")
	assertEncode(t, "\x1b[1;1:2D", EventKeyCode{KeyCode: KeyLeft}, "")
	assertEncode(t, "\x1b[1;3:2B", EventKeyCode{KeyCode: KeyAltDown}, "")
	assertEncode(t, "\x1b[1;131:2B", EventKeyCode{KeyCode: KeyAltDown}, "") // With Num Lock

	// Home, End, Page Up, Page Down, Delete
	assertEncode(t, "\x1b[1;1:2H", EventKeyCode{KeyCode: KeyHome}, "")
	assertEncode(t, "\x1b[1;1:2F", EventKeyCode{KeyCode: KeyEnd}, "")
	assertEncode(t, "\x1b[5;1:2~", EventKeyCode{KeyCode: KeyPgUp}, "")
	assertEncode(t, "\x1b[6;1:2~", EventKeyCode{KeyCode: KeyPgDown}, "")
	assertEncode(t, "\x1b[3;1:2~", EventKeyCode{KeyCode: KeyDelete}, "")

	// Keypad
	assertEncode(t, "\x1b[57414u", EventKeyCode{KeyCode: KeyEnter}, "")
	assertEncode(t, "\x1b[57420u", EventKeyCode{KeyCode: KeyDown}, "")
	assertEncode(t, "\x1b[57422;129u", EventKeyCode{KeyCode: KeyPgDown}, "") // With Num Lock
	assertEncode(t, "\x1b[57404u", EventRune{Rune: '5'}, "")

	// Remainder handling
	assertEncode(t, "\x1b[1;1:2Bq", EventKeyCode{KeyCode: KeyDown}, "q")
}

// Legacy mode never sends release events, so we drop them all
func TestConsumeEncodedEventKittyReleases(t *testing.T) {
	assertSilentlyConsumed(t, "\x1b[27;1:3u")  // Escape
	assertSilentlyConsumed(t, "\x1b[99;5:3u")  // Ctrl-C
	assertSilentlyConsumed(t, "\x1b[113;1:3u") // q
	assertSilentlyConsumed(t, "\x1b[1;1:3B")   // Down
	assertSilentlyConsumed(t, "\x1b[1;3:3B")   // Alt-Down
	assertSilentlyConsumed(t, "\x1b[5;1:3~")   // Page Up
}

// Keys legacy mode doesn't send, or that twin doesn't handle in legacy mode
// either
func TestConsumeEncodedEventKittyUnhandledKeys(t *testing.T) {
	assertSilentlyConsumed(t, "\x1b[97;3u")     // Alt-a
	assertSilentlyConsumed(t, "\x1b[57441u")    // Left Shift
	assertSilentlyConsumed(t, "\x1b[1;5B")      // Ctrl-Down
	assertSilentlyConsumed(t, "\x1b[99999999u") // Not a Unicode code point
}

// The terminal's answer to the kitty keyboard protocol query is not a key
func TestConsumeEncodedEventKittyKeyboardResponse(t *testing.T) {
	event, remainder, incomplete := consumeEncodedEvent("\x1b[?0uq")
	assert.Equal(t, *event, Event(eventKittyKeyboard{}))
	assert.Equal(t, remainder, "q")
	assert.Assert(t, !incomplete)
}

// WezTerm sends an Escape press as a legacy ESC, followed by a kitty protocol
// release. If both arrive in the same read, that's one Escape key press.
//
// Ref: terminal-probe/results.md
func TestProcessInputLegacyEscapeThenKittyRelease(t *testing.T) {
	screen := newInputTestScreen()

	incomplete := screen.processInput("\x1b\x1b[27;1:3u")
	assert.Equal(t, incomplete, "")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyEscape})
}

// WezTerm's legacy ESC Escape press followed by its kitty protocol release can
// be split across reads in the middle of the release. That's still one Escape
// key press.
func TestProcessInputLegacyEscapeThenSplitKittyRelease(t *testing.T) {
	screen := newInputTestScreen()

	incomplete := screen.processInput("\x1b\x1b[27;1")
	assert.Equal(t, incomplete, "\x1b\x1b[27;1")
	assertEvents(t, screen)

	incomplete = screen.processInput(incomplete + ":3u")
	assert.Equal(t, incomplete, "")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyEscape})
}

// A legacy ESC followed by some other key's kitty protocol event is an Escape
// key press, followed by that other key. Here, 'q' is pressed before Escape is
// released.
func TestProcessInputLegacyEscapeThenOtherKittyKey(t *testing.T) {
	screen := newInputTestScreen()

	incomplete := screen.processInput("\x1b\x1b[113;1:1u")
	assert.Equal(t, incomplete, "")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyEscape}, EventRune{Rune: 'q'})
}

// Legacy Alt combinations start with an ESC too. Without an event type, the
// ESC is not a separate Escape key press.
func TestProcessInputLegacyAltPageUpIsNotEscape(t *testing.T) {
	screen := newInputTestScreen()

	incomplete := screen.processInput("\x1b\x1b[5~")
	assert.Equal(t, incomplete, "")
	assertEvents(t, screen)
}

// The kitty keyboard protocol flags go on the alternate screen's own flags
// stack, so they must be pushed after entering it and popped before leaving it.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/#progressive-enhancement
func TestAlternateScreenPushesAndPopsKittyKeyboardFlags(t *testing.T) {
	screen, _, output := newPipeTestScreen(t)
	screen.kittyKeyboard.Store(true)

	screen.renderLock.Lock()
	screen.enterAlternateScreenSessionLocked()
	screen.leaveAlternateScreenSessionLocked()
	screen.renderLock.Unlock()

	enter := strings.Index(output(), "\x1b[?1049h")
	push := strings.Index(output(), "\x1b[>7u")
	pop := strings.Index(output(), "\x1b[<u")
	leave := strings.Index(output(), "\x1b[?1049l")
	assert.Assert(t, enter >= 0, humanizeLowASCII(output()))
	assert.Assert(t, push > enter, humanizeLowASCII(output()))
	assert.Assert(t, pop > push, humanizeLowASCII(output()))
	assert.Assert(t, leave > pop, humanizeLowASCII(output()))
}

// Terminals that didn't answer the query get no kitty keyboard protocol
// sequences
func TestAlternateScreenWithoutKittyKeyboard(t *testing.T) {
	screen, _, output := newPipeTestScreen(t)

	screen.renderLock.Lock()
	screen.enterAlternateScreenSessionLocked()
	screen.leaveAlternateScreenSessionLocked()
	screen.renderLock.Unlock()

	assert.Assert(t, !strings.Contains(output(), "\x1b[>"), humanizeLowASCII(output()))
	assert.Assert(t, !strings.Contains(output(), "\x1b[<u"), humanizeLowASCII(output()))
}

// Like newInputTestScreen(), with the kitty keyboard protocol on
func newKittyInputTestScreen() *terminalScreen {
	screen := newInputTestScreen()
	screen.kittyKeyboard.Store(true)
	return screen
}

// Ghostty and WezTerm send arrow key presses in the kitty form, and scrolling
// with Alternate Scroll Mode (1007) as plain arrows. Once a kitty form press
// has shown that, plain arrows are reported as mouse wheel events.
//
// Ref: terminal-probe/results.md
func TestProcessInputPlainArrowsAfterKittyArrowPressAreScrolling(t *testing.T) {
	for _, press := range []string{
		"\x1b[1;1:1B", // Ghostty
		"\x1b[1;1B",   // WezTerm
	} {
		screen := newKittyInputTestScreen()

		// Before any kitty form press, plain arrows are arrow keys
		screen.processInput("\x1b[B")
		assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown})

		screen.processInput(press)
		assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown})
		screen.processInput("\x1b[1;1:3B")
		assertEvents(t, screen)

		screen.processInput("\x1b[A\x1b[B\x1b[C\x1b[D")
		assertEvents(t, screen,
			EventMouse{Buttons: MouseWheelUp},
			EventMouse{Buttons: MouseWheelDown},
			EventMouse{Buttons: MouseWheelRight},
			EventMouse{Buttons: MouseWheelLeft},
		)

		// Kitty form presses are still arrow keys
		screen.processInput("\x1b[1;1:1A")
		assertEvents(t, screen, EventKeyCode{KeyCode: KeyUp})
	}
}

// iTerm2 and kitty send arrow key presses as plain arrows, followed by kitty
// form repeats and releases. None of those make plain arrows scrolling.
func TestProcessInputPlainArrowPressesStayArrowKeys(t *testing.T) {
	screen := newKittyInputTestScreen()

	screen.processInput("\x1b[B")
	screen.processInput("\x1b[1;1:2B")
	screen.processInput("\x1b[1;1:3B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown}, EventKeyCode{KeyCode: KeyDown})

	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown})
}

// An arrow with modifiers looks the same in legacy mode, so it says nothing
// about how the terminal sends plain presses
func TestProcessInputModifiedArrowsDontMakePlainArrowsScrolling(t *testing.T) {
	screen := newKittyInputTestScreen()

	screen.processInput("\x1b[1;3B") // Alt-Down
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyAltDown})

	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown})
}

// Scrolling never gets release events. If a plain arrow reported as scrolling
// gets one anyway, it was a key press, and plain arrows are arrow keys from
// then on, even after more kitty form presses.
func TestProcessInputReleaseAfterPlainArrowStopsScrolling(t *testing.T) {
	screen := newKittyInputTestScreen()

	screen.processInput("\x1b[1;1:1B")
	screen.processInput("\x1b[1;1:3B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown})

	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventMouse{Buttons: MouseWheelDown})
	screen.processInput("\x1b[1;1:3B")
	assertEvents(t, screen)

	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown})

	screen.processInput("\x1b[1;1:1B")
	screen.processInput("\x1b[1;1:3B")
	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown}, EventKeyCode{KeyCode: KeyDown})
}

// Scrolling while holding an arrow key doesn't make the key's release look
// like the release of a plain arrow, whichever way the scrolling goes
func TestProcessInputReleaseOfHeldArrowKeepsScrolling(t *testing.T) {
	for held, key := range map[string]KeyCode{"A": KeyUp, "B": KeyDown} {
		t.Run("hold "+held, func(t *testing.T) {
			testReleaseOfHeldArrowKeepsScrolling(t, held, key)
		})
	}
}

func testReleaseOfHeldArrowKeepsScrolling(t *testing.T, held string, key KeyCode) {
	screen := newKittyInputTestScreen()

	// Ghostty: press, repeat, scroll down, release
	screen.processInput("\x1b[1;1:1" + held)
	screen.processInput("\x1b[1;1:2" + held)
	screen.processInput("\x1b[B")
	screen.processInput("\x1b[1;1:3" + held)
	assertEvents(t, screen,
		EventKeyCode{KeyCode: key},
		EventKeyCode{KeyCode: key},
		EventMouse{Buttons: MouseWheelDown},
	)

	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventMouse{Buttons: MouseWheelDown})
}

// Without the kitty keyboard protocol, an arrow with a modifier parameter
// can't come from it, so it says nothing about what plain arrows mean
func TestProcessInputPlainArrowsWithoutKittyKeyboardAreKeys(t *testing.T) {
	screen := newInputTestScreen()

	screen.processInput("\x1b[1;1B")
	screen.processInput("\x1b[B")
	assertEvents(t, screen, EventKeyCode{KeyCode: KeyDown}, EventKeyCode{KeyCode: KeyDown})
}
