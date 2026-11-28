package keycheck

import (
	"strings"
	"testing"
	"time"

	"gotest.tools/v3/assert"
)

// What Write() writes, ParseRecording() reads back unchanged
func TestRecordingRoundTrip(t *testing.T) {
	recorded, err := time.Parse(time.RFC3339, "2026-11-28T22:10:00+01:00")
	assert.NilError(t, err)

	recording := Recording{
		Terminal: "iTerm2 3.7.9, macOS",
		Recorded: recorded,
		Steps: []StepRecording{
			{
				Name:   SetupStepName,
				Result: ResultRecorded,
				Reads:  []Read{{Delay: 0, Input: "\x1b[?0u\x1b[12;40R"}},
			},
			{
				Name:   "escape",
				Result: ResultPass,
				Reads: []Read{
					{Delay: 1203400 * time.Microsecond, Input: "\x1b[27u"},
					{Delay: 81 * time.Millisecond, Input: "\x1b[27;1:3u"},
				},
			},
			{Name: "ctrl-shift-c", Result: ResultSkip},
			{Name: "letters", Result: ResultFail, Reads: []Read{{Delay: time.Second, Input: "aбc \"\\"}}},
		},
	}

	builder := strings.Builder{}
	assert.NilError(t, recording.Write(&builder))

	parsed, err := ParseRecording(strings.NewReader(builder.String()))
	assert.NilError(t, err)
	assert.DeepEqual(t, parsed, recording)
}

func TestStepMatches(t *testing.T) {
	twice := Step{Expected: []string{"a", "b"}}
	assert.Assert(t, twice.Matches([]string{"a", "b"}))
	assert.Assert(t, !twice.Matches([]string{"a"}))
	assert.Assert(t, !twice.Matches([]string{"a", "b", "b"}))
	assert.Assert(t, !twice.Matches([]string{"b", "a"}))

	hold := Step{Expected: []string{"a"}, AtLeast: 3}
	assert.Assert(t, hold.Matches([]string{"a", "a", "a", "a"}))
	assert.Assert(t, !hold.Matches([]string{"a", "a"}))
	assert.Assert(t, !hold.Matches([]string{"a", "a", "a", "b"}))

	recordOnly := Step{}
	assert.Assert(t, !recordOnly.Matches(nil))
}

// Recordings refer to steps by name, so names must be unique
func TestStepNamesAreUnique(t *testing.T) {
	seen := map[string]bool{SetupStepName: true}
	for _, step := range Steps {
		assert.Assert(t, !seen[step.Name], step.Name)
		seen[step.Name] = true
	}
}
