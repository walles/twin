package twin_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/walles/twin"
	"github.com/walles/twin/internal/keycheck"
	"gotest.tools/v3/assert"
)

// Terminal input recorded by twin-record must keep giving the expected events.
//
// Only steps that passed when recorded are checked. Steps that failed are
// terminal bugs or things twin didn't handle at the time, so the replay just
// logs how they look now.
//
// Ref: terminal-probe/README.md
func TestRecordings(t *testing.T) {
	paths, err := filepath.Glob("terminal-probe/recordings/*.txt")
	assert.NilError(t, err)

	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			replayRecording(t, path)
		})
	}
}

func replayRecording(t *testing.T, path string) {
	contents, err := os.ReadFile(path)
	assert.NilError(t, err)

	recording, err := keycheck.ParseRecording(strings.NewReader(string(contents)))
	assert.NilError(t, err)

	// One replayer for the whole recording, like one screen for the whole
	// session
	replayer := twin.NewInputReplayer()
	for _, stepRecording := range recording.Steps {
		var events []string
		for _, read := range stepRecording.Reads {
			for _, event := range replayer.Feed(read.Input) {
				events = append(events, keycheck.Describe(event))
			}
		}

		if stepRecording.Name == keycheck.SetupStepName {
			assert.Assert(t, len(events) == 0, "Setup gave events: %v", events)
			continue
		}

		step := keycheck.FindStep(stepRecording.Name)
		if step == nil {
			t.Logf("%s: no such step any more, not checked", stepRecording.Name)
			continue
		}

		if step.Name == "scroll-down" {
			assertScrolling(t, path, events)
			continue
		}

		matches := step.Matches(events)
		if stepRecording.Result == keycheck.ResultPass {
			assert.Check(t, matches, "%s: expected %v, got %v", step.Name, step.Expected, events)
			continue
		}

		if stepRecording.Result == keycheck.ResultFail {
			t.Logf("%s: failed when recorded, now matches=%v, got %v", step.Name, matches, events)
		}
	}
}

// Recordings whose scrolling twin reports as mouse wheel events. Scrolling in
// the others arrives as arrow keys.
//
// These are file name prefixes, so they cover recordings rather than
// terminals. A new recording of one of these terminals, made with settings
// that make it scroll differently, needs its own entry here.
//
// Ref: terminal-probe/results.md
var wheelScrollingRecordings = []string{
	"alacritty-",    // SS3 arrows
	"ghostty-",      // Plain arrows, after kitty form arrow presses
	"terminal.app-", // Mouse tracking
	"wezterm-",      // Plain arrows, after kitty form arrow presses
}

// Scrolling down must give either only mouse wheel events or only arrow keys,
// depending on the recording, and at least one of them must go down. Some
// recordings have a bit of sideways scrolling too.
func assertScrolling(t *testing.T, path string, events []string) {
	t.Helper()
	if len(events) == 0 {
		t.Logf("scroll-down: no events, not checked")
		return
	}

	wantWheel := false
	for _, prefix := range wheelScrollingRecordings {
		if strings.HasPrefix(filepath.Base(path), prefix) {
			wantWheel = true
		}
	}

	down := "EventKeyCode KeyDown"
	if wantWheel {
		down = "EventMouse WheelDown"
	}
	assert.Check(t, slices.Contains(events, down), "scroll-down: expected %s, got %v", down, events)

	for _, event := range events {
		isWheel := strings.HasPrefix(event, "EventMouse")
		if isWheel == wantWheel {
			continue
		}

		assert.Check(t, false, "scroll-down: expected wheel events=%v, got %v", wantWheel, events)
		return
	}
}
