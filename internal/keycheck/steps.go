package keycheck

// Step is one thing the person running twin-record is asked to do, and the
// events twin should report for it.
type Step struct {
	// Identifies the step in recording files. Don't rename a step once
	// recordings of it exist.
	Name string

	// What to ask the person to do
	Prompt string

	// Expected events, as described by Describe(), in order. If empty, the
	// step's input is recorded but not checked.
	Expected []string

	// If set, Expected must have exactly one entry, and the step expects that
	// event repeated at least this many times, and nothing else.
	AtLeast int
}

const (
	escape    = "EventKeyCode KeyEscape"
	down      = "EventKeyCode KeyDown"
	ctrlC     = "EventRune '\\x03'"
	runePlain = "EventRune "
)

// Steps lists what twin-record asks for, in order.
//
// Ctrl-Z isn't here, since twin suspends on it. Test it by hand.
var Steps = []Step{
	{Name: "escape", Prompt: "Tap Escape once", Expected: []string{escape}},
	{Name: "down-twice", Prompt: "Tap Down twice", Expected: []string{down, down}},
	{Name: "down-hold", Prompt: "Hold Down for about a second", Expected: []string{down}, AtLeast: 5},
	{
		Name:     "up-left-right",
		Prompt:   "Tap Up, Left, then Right",
		Expected: []string{"EventKeyCode KeyUp", "EventKeyCode KeyLeft", "EventKeyCode KeyRight"},
	},
	{
		Name:     "alt-arrows",
		Prompt:   "Alt-Up, then Alt-Down (Option on a Mac)",
		Expected: []string{"EventKeyCode KeyAltUp", "EventKeyCode KeyAltDown"},
	},
	{
		Name:     "alt-left-right",
		Prompt:   "Alt-Left, then Alt-Right (Option on a Mac)",
		Expected: []string{"EventKeyCode KeyAltLeft", "EventKeyCode KeyAltRight"},
	},
	{
		Name:     "page-up-down",
		Prompt:   "Page Up, then Page Down (fn-Up, fn-Down on a Mac)",
		Expected: []string{"EventKeyCode KeyPgUp", "EventKeyCode KeyPgDown"},
	},
	{
		Name:     "home-end",
		Prompt:   "Home, then End (fn-Left, fn-Right on a Mac)",
		Expected: []string{"EventKeyCode KeyHome", "EventKeyCode KeyEnd"},
	},
	{Name: "delete", Prompt: "Forward Delete (fn-Backspace on a Mac)", Expected: []string{"EventKeyCode KeyDelete"}},
	{Name: "backspace", Prompt: "Backspace", Expected: []string{"EventKeyCode KeyBackspace"}},
	{Name: "enter", Prompt: "Enter", Expected: []string{"EventKeyCode KeyEnter"}},
	{Name: "letters", Prompt: "Type abc, on a Latin layout", Expected: []string{runePlain + "'a'", runePlain + "'b'", runePlain + "'c'"}},
	{Name: "shift-letter", Prompt: "Type a capital A, using Shift", Expected: []string{runePlain + "'A'"}},
	{Name: "ctrl-b", Prompt: "Ctrl-B", Expected: []string{"EventRune '\\x02'"}},
	{Name: "ctrl-c", Prompt: "Ctrl-C", Expected: []string{ctrlC}},
	{
		Name:     "ctrl-shift-c",
		Prompt:   "Ctrl-Shift-C. Wait to skip if your terminal copies on it.",
		Expected: []string{ctrlC},
	},
	{
		Name:     "ctrl-c-non-latin",
		Prompt:   "Ctrl-C on a non-Latin layout, like Ukrainian. Switch to one first if needed, or wait to skip.",
		Expected: []string{ctrlC},
	},
	{Name: "scroll-down", Prompt: "Scroll down a bit, with a trackpad or a mouse wheel"},
}

// Matches tells whether events, as described by Describe(), are what the step
// expects. Always false for steps without expectations.
func (step Step) Matches(events []string) bool {
	if len(step.Expected) == 0 {
		return false
	}

	if step.AtLeast > 0 {
		if len(events) < step.AtLeast {
			return false
		}

		for _, event := range events {
			if event != step.Expected[0] {
				return false
			}
		}

		return true
	}

	if len(events) != len(step.Expected) {
		return false
	}

	for i, event := range events {
		if event != step.Expected[i] {
			return false
		}
	}

	return true
}

// FindStep returns the step with the given name, or nil if there is none.
func FindStep(name string) *Step {
	for i := range Steps {
		if Steps[i].Name == name {
			return &Steps[i]
		}
	}

	return nil
}
