package twin

import (
	"fmt"
	"regexp"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// The kitty keyboard protocol flags we enable: disambiguate escape codes (1),
// report event types (2) and report alternate keys (4).
//
// Flag 2 alone makes kitty send Escape releases as a legacy ESC, so that one
// Escape tap looks like two.
//
// Flag 4 adds the base layout key. Without it, Ctrl-C on a non-Latin layout,
// like Ukrainian, arrives as Ctrl-С, and legacy mode would have sent \x03.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/#progressive-enhancement
// Ref: terminal-probe/results.md
const kittyKeyboardFlags = 7

// Example response: "\x1b[?0u", meaning the terminal supports the kitty
// keyboard protocol and has no flags set.
var kittyKeyboardResponseRegex = regexp.MustCompile(`^\x1b\[\?[0-9]+u$`)

// Internal event, handled by processInput() and never posted: The terminal's
// response to the kitty keyboard protocol query
type eventKittyKeyboard struct{}

// A kitty keyboard protocol key event, in one of these forms:
//
//	CSI number : shifted-key : base-layout-key ; modifiers : event-type u
//	CSI 1 ; modifiers : event-type [ABCDHF]
//	CSI number ; modifiers : event-type ~
//
// Everything after the number is optional. Associated text (a third parameter)
// needs a flag we don't enable, but we accept it anyway.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/#an-overview
var kittyKeyEventRegex = regexp.MustCompile(`^\x1b\[(?P<number>[0-9]*)(?::[0-9]*(?::(?P<base>[0-9]*))?)?(?:;(?P<modifiers>[0-9]*)(?::(?P<eventType>[0-9]+))?(?:;[0-9:]*)?)?(?P<final>[u~ABCDHF])$`)

var (
	kittyNumberGroup    = kittyKeyEventRegex.SubexpIndex("number")
	kittyBaseGroup      = kittyKeyEventRegex.SubexpIndex("base")
	kittyModifiersGroup = kittyKeyEventRegex.SubexpIndex("modifiers")
	kittyEventTypeGroup = kittyKeyEventRegex.SubexpIndex("eventType")
	kittyFinalGroup     = kittyKeyEventRegex.SubexpIndex("final")
)

const (
	kittyModifierShift = 1 << 0
	kittyModifierCtrl  = 1 << 2

	kittyModifierCapsLock = 1 << 6
	kittyModifierNumLock  = 1 << 7
)

const kittyEventRelease = 3

// What the kitty keyboard protocol keypad keys send in legacy mode, with
// application keypad mode off.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/#functional-key-definitions
var kittyKeypadToLegacy = map[int]string{
	57399: "0",
	57400: "1",
	57401: "2",
	57402: "3",
	57403: "4",
	57404: "5",
	57405: "6",
	57406: "7",
	57407: "8",
	57408: "9",
	57409: ".",
	57410: "/",
	57411: "*",
	57412: "-",
	57413: "+",
	57414: "\r", // Enter
	57415: "=",
	57417: "\x1b[D",  // Left
	57418: "\x1b[C",  // Right
	57419: "\x1b[A",  // Up
	57420: "\x1b[B",  // Down
	57421: "\x1b[5~", // Page Up
	57422: "\x1b[6~", // Page Down
	57423: "\x1b[H",  // Home
	57424: "\x1b[F",  // End
	57426: "\x1b[3~", // Delete
}

// Turn a kitty keyboard protocol key event into what the same key sends in
// legacy mode, so that the rest of twin only needs to know the legacy encoding.
//
// isKeyEvent is false if sequence isn't a kitty key event at all. Otherwise,
// legacy is "" for events that legacy mode wouldn't send: releases, and keys
// we don't know how to translate.
//
// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/
func kittyKeyEventToLegacy(sequence string) (legacy string, isKeyEvent bool) {
	match := kittyKeyEventRegex.FindStringSubmatch(sequence)
	if match == nil {
		return "", false
	}

	numberString := match[kittyNumberGroup]
	baseString := match[kittyBaseGroup]
	modifiersString := match[kittyModifiersGroup]
	eventTypeString := match[kittyEventTypeGroup]
	final := match[kittyFinalGroup]

	if eventTypeString != "" {
		// Legacy mode only sends presses and repeats. Reporting releases as
		// key events would make every key act twice.
		eventType, err := strconv.Atoi(eventTypeString)
		if err != nil || eventType == kittyEventRelease {
			return "", true
		}
	}

	// The modifiers parameter is 1 plus a bit mask
	modifiers := 0
	if modifiersString != "" {
		parsed, err := strconv.Atoi(modifiersString)
		if err != nil || parsed < 1 {
			return "", true
		}

		modifiers = parsed - 1
	}

	// Legacy mode doesn't report lock keys
	modifiers &^= kittyModifierCapsLock | kittyModifierNumLock

	if final != "u" {
		// Arrows, Home, End, Page Up, Page Down and friends. Their legacy
		// encoding is the same, minus the event type and the lock keys.
		if numberString == "" {
			numberString = "1"
		}

		if modifiers == 0 {
			if final == "~" {
				return "\x1b[" + numberString + "~", true
			}

			return "\x1b[" + final, true
		}

		return fmt.Sprint("\x1b[", numberString, ";", modifiers+1, final), true
	}

	number, err := strconv.Atoi(numberString)
	if err != nil {
		return "", true
	}

	// For ASCII keys, legacy mode sends the Ctrl character of the key as typed,
	// so Ctrl-C on Dvorak, where C is on the I key, still sends \x03. Other
	// keys have no legacy Ctrl characters, so legacy mode goes by the base
	// layout key instead, and Ctrl-С on a Ukrainian layout sends the same as
	// Ctrl-C.
	ctrlKey := number
	isAscii := number < utf8.RuneSelf
	if !isAscii && baseString != "" {
		ctrlKey, err = strconv.Atoi(baseString)
		if err != nil {
			return "", true
		}
	}

	switch modifiers {
	case 0:
		if keypad, found := kittyKeypadToLegacy[number]; found {
			return keypad, true
		}

		if number >= 57344 && number <= 63743 {
			// Some other functional key, from the Unicode Private Use Area
			return "", true
		}

		if number > unicode.MaxRune || !utf8.ValidRune(rune(number)) {
			return "", true
		}

		// Escape (27), plus Enter (13), Tab (9) and Backspace (127) in case some
		// terminal encodes those as well
		return string(rune(number)), true

	case kittyModifierShift:
		switch number {
		case 27, 13, 127:
			// Shift doesn't change these in legacy mode
			return string(rune(number)), true
		}

		return "", true

	case kittyModifierCtrl:
		if control, found := legacyCtrlMapping(ctrlKey); found {
			return string(control), true
		}

		return "", true

	case kittyModifierCtrl | kittyModifierShift:
		// Shift doesn't change Ctrl-letter in legacy mode. Terminals report
		// the unshifted key, but accept the shifted one too.
		if ctrlKey >= 'A' && ctrlKey <= 'Z' {
			ctrlKey += 'a' - 'A'
		}
		if ctrlKey < 'a' || ctrlKey > 'z' {
			return "", true
		}

		return string(rune(ctrlKey - 'a' + 1)), true

	default:
		return "", true
	}
}

// Ref: https://sw.kovidgoyal.net/kitty/keyboard-protocol/#legacy-ctrl-mapping-of-ascii-keys
func legacyCtrlMapping(key int) (rune, bool) {
	switch {
	case key >= 'a' && key <= 'z':
		return rune(key - 'a' + 1), true
	case key == ' ' || key == '@' || key == '2':
		return 0, true
	case key == '[' || key == '3':
		return '\x1b', true
	case key == '\\' || key == '4':
		return '\x1c', true
	case key == ']' || key == '5':
		return '\x1d', true
	case key == '^' || key == '6' || key == '~':
		return '\x1e', true
	case key == '_' || key == '7' || key == '/':
		return '\x1f', true
	case key == '?' || key == '8':
		return '\x7f', true
	}

	return 0, false
}
