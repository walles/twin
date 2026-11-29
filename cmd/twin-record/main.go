// Command twin-record asks for one key press after another, checks what twin
// makes of each, and saves what the terminal sent to a recording file. The
// recording is then replayed by twin's tests, so that later twin changes get
// checked against this terminal without anyone pressing keys.
//
// This is a development tool, not a stable interface. Its name, location,
// flags and output may change at any time.
//
// Run it from the twin repository root, in the terminal under test:
//
//	go run ./cmd/twin-record -terminal "iTerm2 3.7.9, macOS"
//
// Each step moves on by itself once twin reports the expected events, or after
// a few seconds of unexpected ones. Wait to skip a step. Ctrl-C or q exits
// early, except in steps that ask for them, and still saves the recording.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/walles/twin"
	"github.com/walles/twin/internal/keycheck"
	"github.com/walles/twin/internal/rawinput"
)

const recordingsDir = "terminal-probe/recordings"

// After the expected events, wait this long for more input before passing a
// step. Catches anything unexpected, like a second Escape. Releases come within
// about 125ms of the press in iTerm2, and kitty sends its legacy ESC Escape
// release with flag 2 alone 72ms after the press.
const passQuiet = 250 * time.Millisecond

// After unexpected events, wait this long for more input before failing a step
const failQuiet = 3 * time.Second

// After input in a step without expectations, wait this long for more
const recordQuiet = 1500 * time.Millisecond

// Without any input, skip a step after this long
const skipAfter = 15 * time.Second

// recorder collects raw input from twin's input goroutine, and events from the
// main goroutine.
type recorder struct {
	lock sync.Mutex

	recording keycheck.Recording

	// Index into recording.Steps of the step currently being recorded
	current int

	lastReadTime time.Time
	stepStart    time.Time

	// Events in the current step, as described by keycheck.Describe()
	events []string
}

func (r *recorder) onRawInput(input string) {
	r.lock.Lock()
	defer r.lock.Unlock()

	now := time.Now()
	var delay time.Duration
	if !r.lastReadTime.IsZero() {
		delay = now.Sub(r.lastReadTime)
	}
	r.lastReadTime = now

	if r.current >= len(r.recording.Steps) {
		// The step in progress was dropped when quitting early, and twin's
		// input goroutine may still deliver input after that
		return
	}

	step := &r.recording.Steps[r.current]
	step.Reads = append(step.Reads, keycheck.Read{Delay: delay, Input: input})
}

// Finish the current step with the given result, and start the next one.
// Returns false if there are no more steps.
func (r *recorder) advance(result string) bool {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.recording.Steps[r.current].Result = result
	r.events = nil
	r.stepStart = time.Now()

	stepIndex := len(r.recording.Steps) - 1 // Not counting the setup step
	if stepIndex >= len(keycheck.Steps) {
		return false
	}

	name := keycheck.Steps[stepIndex].Name
	r.recording.Steps = append(r.recording.Steps, keycheck.StepRecording{Name: name})
	r.current = len(r.recording.Steps) - 1
	return true
}

// The step being recorded, never the setup step
func (r *recorder) currentStep() keycheck.Step {
	return keycheck.Steps[r.current-1]
}

// Decide whether the current step is done. Returns its result, or "" if it
// isn't done yet.
func (r *recorder) result(now time.Time) string {
	r.lock.Lock()
	defer r.lock.Unlock()

	step := r.currentStep()

	// A late release from the previous step gives no events, so for checked
	// steps only events count. Otherwise such a release would start the fail
	// countdown before the person has pressed anything.
	hasInput := len(r.events) > 0
	if len(step.Expected) == 0 {
		hasInput = len(r.recording.Steps[r.current].Reads) > 0
	}
	if !hasInput {
		if now.Sub(r.stepStart) >= skipAfter {
			return keycheck.ResultSkip
		}

		return ""
	}

	quiet := now.Sub(r.lastReadTime)
	if len(step.Expected) == 0 {
		if quiet >= recordQuiet {
			return keycheck.ResultRecorded
		}

		return ""
	}

	if step.Matches(r.events) && quiet >= passQuiet {
		return keycheck.ResultPass
	}

	if quiet >= failQuiet {
		return keycheck.ResultFail
	}

	return ""
}

func main() {
	terminal := flag.String("terminal", "", `name and version of the terminal under test, plus OS and non-default settings, like "iTerm2 3.7.9, macOS"`)
	flag.Parse()
	if *terminal == "" {
		fmt.Fprintln(os.Stderr, `Please tell which terminal this is, like: -terminal "iTerm2 3.7.9, macOS"`)
		os.Exit(1)
	}

	_, err := os.Stat(recordingsDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Please run this from the twin repository root:", err)
		os.Exit(1)
	}
	path := filepath.Join(recordingsDir, fileName(*terminal))

	r := &recorder{
		recording: keycheck.Recording{
			Terminal: *terminal,
			Recorded: time.Now(),
			Steps:    []keycheck.StepRecording{{Name: keycheck.SetupStepName}},
		},
	}

	// Before creating the screen, so that the setup step gets the answers to
	// twin's terminal queries
	rawinput.SetHook(r.onRawInput)

	screen, err := twin.NewScreen(twin.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	r.advance(keycheck.ResultRecorded)
	run(screen, r)
	screen.Close()

	err = writeRecording(path, r)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	printSummary(path, r)
}

func run(screen twin.Screen, r *recorder) {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()

	for {
		draw(screen, r)

		select {
		case event := <-screen.Events():
			if _, isExit := event.(twin.EventExit); isExit {
				return
			}

			if _, isResize := event.(twin.EventResize); isResize {
				// Not input, just redraw
				continue
			}

			description := keycheck.Describe(event)
			if isQuit(description, r.currentStep()) {
				return
			}

			r.lock.Lock()
			r.events = append(r.events, description)
			r.lock.Unlock()

		case <-ticker.C:
		}

		result := r.result(time.Now())
		if result == "" {
			continue
		}

		if !r.advance(result) {
			return
		}
	}
}

// Ctrl-C and q quit, except in steps that ask for them
func isQuit(description string, step keycheck.Step) bool {
	if description != "EventRune '\\x03'" && description != "EventRune 'q'" {
		return false
	}

	return !slices.Contains(step.Expected, description)
}

// Like "iterm2-3.7.9-macos.txt" for "iTerm2 3.7.9, macOS"
func fileName(terminal string) string {
	nonWord := regexp.MustCompile(`[^a-z0-9.]+`)
	slug := nonWord.ReplaceAllString(strings.ToLower(terminal), "-")
	return strings.Trim(slug, "-.") + ".txt"
}

func writeRecording(path string, r *recorder) error {
	r.lock.Lock()
	defer r.lock.Unlock()

	// Drop the step that was in progress when quitting early
	steps := r.recording.Steps
	if steps[len(steps)-1].Result == "" {
		r.recording.Steps = steps[:len(steps)-1]
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}

	err = r.recording.Write(file)
	if err != nil {
		_ = file.Close()
		return err
	}

	return file.Close()
}

func printSummary(path string, r *recorder) {
	failed := 0
	for _, step := range r.recording.Steps {
		if step.Name == keycheck.SetupStepName {
			continue
		}

		fmt.Printf("%-8s %s\n", step.Result, step.Name)
		if step.Result == keycheck.ResultFail {
			failed++
		}
	}

	fmt.Println()
	fmt.Println("Recording saved to", path)
	if failed > 0 {
		fmt.Println(failed, "step(s) failed. Replay with: go test -run TestRecordings -v .")
	}
}

func draw(screen twin.Screen, r *recorder) {
	r.lock.Lock()
	defer r.lock.Unlock()

	screen.Clear()
	width, _ := screen.Size()

	headerStyle := twin.StyleDefault.WithAttr(twin.AttrReverse)
	header := "twin-record: " + r.recording.Terminal + ". Wait to skip a step, Ctrl-C or q exits."
	column := drawText(screen, 0, 0, header, headerStyle)
	for ; column < width; column++ {
		screen.SetCell(column, 0, twin.StyledRune{Rune: ' ', Style: headerStyle})
	}

	step := r.currentStep()
	prompt := fmt.Sprintf("Step %d/%d: %s", r.current, len(keycheck.Steps), step.Prompt)
	drawText(screen, 0, 2, prompt, twin.StyleDefault.WithAttr(twin.AttrBold))

	got := "Waiting..."
	if len(r.events) > 0 {
		got = "Got: " + strings.Join(r.events, ", ")
	}
	drawText(screen, 2, 3, got, twin.StyleDefault)

	// Finished steps, newest first
	dimStyle := twin.StyleDefault.WithAttr(twin.AttrDim)
	row := 5
	for i := r.current - 1; i >= 1; i-- {
		finished := r.recording.Steps[i]
		drawText(screen, 0, row, fmt.Sprintf("%-8s %s", finished.Result, finished.Name), dimStyle)
		row++
	}

	screen.Show()
}

func drawText(screen twin.Screen, column int, row int, text string, style twin.Style) int {
	for _, r := range text {
		column += screen.SetCell(column, row, twin.StyledRune{Rune: r, Style: style})
	}
	return column
}
