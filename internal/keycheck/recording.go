package keycheck

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// SetupStepName names the pseudo step holding what the terminal sent before the
// first real step, like the answers to twin's terminal queries.
const SetupStepName = "setup"

// Step results in recordings
const (
	ResultPass     = "pass"
	ResultFail     = "fail"
	ResultSkip     = "skip"
	ResultRecorded = "recorded" // Recorded but not checked
)

// Read is one chunk of input, as twin read it from the terminal
type Read struct {
	// Time since the previous read
	Delay time.Duration

	Input string
}

// StepRecording is what the terminal sent during one step
type StepRecording struct {
	Name   string
	Result string
	Reads  []Read
}

// Recording is what one terminal sent during a twin-record session
type Recording struct {
	// Name and version of the terminal, plus anything else worth knowing,
	// like the OS or non-default settings
	Terminal string

	Recorded time.Time

	Steps []StepRecording
}

// Write writes the recording in a line based text format that ParseRecording()
// reads, and that's meant to be readable and diffable by humans too.
func (recording Recording) Write(writer io.Writer) error {
	builder := strings.Builder{}
	builder.WriteString("# Recorded by twin-record, see terminal-probe/README.md\n")
	fmt.Fprintf(&builder, "terminal %s\n", recording.Terminal)
	fmt.Fprintf(&builder, "recorded %s\n", recording.Recorded.Format(time.RFC3339))

	for _, step := range recording.Steps {
		builder.WriteString("\n")
		fmt.Fprintf(&builder, "step %s\n", step.Name)
		fmt.Fprintf(&builder, "result %s\n", step.Result)
		for _, read := range step.Reads {
			delayMs := float64(read.Delay.Microseconds()) / 1000
			fmt.Fprintf(&builder, "read %+.1fms %s\n", delayMs, strconv.Quote(read.Input))
		}
	}

	_, err := io.WriteString(writer, builder.String())
	return err
}

// ParseRecording reads a recording in the format Recording.Write() writes
func ParseRecording(reader io.Reader) (Recording, error) {
	recording := Recording{}
	var step *StepRecording

	scanner := bufio.NewScanner(reader)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		keyword, value, _ := strings.Cut(line, " ")
		switch keyword {
		case "terminal":
			recording.Terminal = value

		case "recorded":
			recorded, err := time.Parse(time.RFC3339, value)
			if err != nil {
				return Recording{}, fmt.Errorf("line %d: %w", lineNumber, err)
			}

			recording.Recorded = recorded

		case "step":
			recording.Steps = append(recording.Steps, StepRecording{Name: value})
			step = &recording.Steps[len(recording.Steps)-1]

		case "result":
			if step == nil {
				return Recording{}, fmt.Errorf("line %d: result before any step", lineNumber)
			}

			step.Result = value

		case "read":
			if step == nil {
				return Recording{}, fmt.Errorf("line %d: read before any step", lineNumber)
			}

			read, err := parseRead(value)
			if err != nil {
				return Recording{}, fmt.Errorf("line %d: %w", lineNumber, err)
			}

			step.Reads = append(step.Reads, read)

		default:
			return Recording{}, fmt.Errorf("line %d: unknown keyword %q", lineNumber, keyword)
		}
	}

	err := scanner.Err()
	if err != nil {
		return Recording{}, err
	}

	return recording, nil
}

// Parses a read line's value, like `+81.0ms "\x1b[27;1:3u"`
func parseRead(value string) (Read, error) {
	delayString, quoted, found := strings.Cut(value, " ")
	if !found {
		return Read{}, fmt.Errorf("no input in read %q", value)
	}

	delay, err := time.ParseDuration(strings.TrimPrefix(delayString, "+"))
	if err != nil {
		return Read{}, err
	}

	input, err := strconv.Unquote(quoted)
	if err != nil {
		return Read{}, fmt.Errorf("input in read %q: %w", value, err)
	}

	return Read{Delay: delay, Input: input}, nil
}
