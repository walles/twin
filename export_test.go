package twin

// InputReplayer feeds recorded terminal input through the same parsing as a
// real screen's input loop, for tests outside of this package.
type InputReplayer struct {
	screen     *terminalScreen
	incomplete string
}

func NewInputReplayer() *InputReplayer {
	return &InputReplayer{screen: &terminalScreen{events: make(chan Event, 1000)}}
}

// Feed parses one chunk of input, as read from the terminal, and returns the
// events it gave. An escape sequence split across chunks gives its event when
// its last chunk is fed.
func (replayer *InputReplayer) Feed(input string) []Event {
	replayer.incomplete = replayer.screen.processInput(replayer.incomplete + input)

	// Like NewScreen(), but without its exclusions of some terminals, which
	// send no kitty form arrows anyway
	replayer.screen.kittyKeyboard.Store(replayer.screen.terminalKittyKeyboard)

	var events []Event
	for len(replayer.screen.events) > 0 {
		events = append(events, <-replayer.screen.events)
	}

	return events
}
