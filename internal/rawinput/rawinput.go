// Package rawinput lets the development tools in this module see what twin
// reads from the terminal, before twin parses it.
package rawinput

import "sync/atomic"

var hook atomic.Pointer[func(input string)]

// SetHook makes twin call newHook with every chunk of input it reads from the
// terminal, before parsing it. Chunk boundaries are kept, since they matter
// for parsing.
//
// newHook is called on twin's input goroutine, so it must not block. Set it
// before creating the screen to also see the answers to twin's terminal
// queries.
func SetHook(newHook func(input string)) {
	hook.Store(&newHook)
}

// Report passes input to the hook, if there is one.
func Report(input string) {
	current := hook.Load()
	if current == nil {
		return
	}

	(*current)(input)
}
