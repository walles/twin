# Terminal Probe

A tool for finding out how terminals encode input, made for telling mouse wheel
/ trackpad scrolling apart from arrow key presses. See
[results.md](results.md) for the goal, the results so far, the proposed rules
for twin, and the implementation plan with what's left to do.

## How the Probe Works

`probe.py` runs in the terminal under test. It needs only Python 3,
no packages.

```sh
python3 terminal-probe/probe.py
```

- Every read from the terminal is appended to `terminal-probe/tmp/log.txt`,
  with a timestamp and the time since the previous line.
- Control it by appending lines to `terminal-probe/tmp/commands`:
  - `say <text>` shows an instruction on the probe's top line, and logs it
  - `send <bytes>` writes to the terminal, Python escapes allowed
  - `clear` clears the on-screen history
  - `quit` exits
- Ctrl-C exits, both as `\x03` and as kitty's `\x1b[99;5u`.
- It starts in the alternate screen with 1007 enabled, like twin, and resets
  kitty flags, mouse modes and 1007 on exit.

The person runs the probe and does what the top line says. The agent appends
commands, then reads the log. Example:

```sh
printf '%s\n' 'send \x1b[?u\x1b[?1007$p\x1b[6n' 'clear' \
  'say Step 1: tap Down twice, then scroll down a bit. Then tell Claude "done".' \
  >> terminal-probe/tmp/commands
```

## Steps per Terminal

Run these in order, reading the log after each.

1. Queries: `send \x1b[?u\x1b[?1007$p\x1b[6n`. The cursor position answer
   (`\x1b[…R`) always comes last. A `\x1b[?…u` answer before it means kitty
   protocol support.
2. Defaults: tap Down twice, then scroll down a bit.
3. Application cursor keys: `send \x1b[?1h`, same as step 2, then
   `send \x1b[?1l`. Skippable, it has never made a difference.
4. Only if step 1 showed kitty protocol support: `send \x1b[=3;1u`, then: tap
   Escape once, wait a second, tap Escape again, tap Down twice, hold Down for
   a second, Ctrl-B, the letter a, scroll down and up a bit. Then
   `send \x1b[=0;1u`. Flags 3, because with flag 2 alone kitty sends
   Escape's release as a plain `\x1b`, and a single Escape must stay single.

What to look for: anything that differs between key presses and scrolling, in
encoding, in what follows in the same read, or in release events.

Add the results to the table in [results.md](results.md).

## macOS Specifics

- iTerm2: has a setting for sending arrow keys on scroll in the alternate
  screen, and supports the kitty protocol in recent versions. Note the
  version and settings.
- Terminal.app: twin's `terminalHasArrowKeysEmulation()` says it's better off
  with mouse tracking, so it may not turn scrolling into arrows at all. Step 2
  shows whether it does.
- Note whether the scrolling was done with a trackpad or a mouse wheel.

## Recording a Terminal

`twin-record` asks for one key after another, checks what twin reports for
each, and saves what the terminal sent to `terminal-probe/recordings/`. Run it
from the repository root, in the terminal under test:

```sh
go run ./cmd/twin-record -terminal "iTerm2 3.7.9, macOS"
```

Include the terminal version, the OS, and any non-default settings that
matter, like WezTerm's `enable_kitty_keyboard = true`. That text also names
the recording file.

Each step moves on by itself: shortly after twin reports the expected events
(pass), or a few seconds after unexpected ones (fail). Wait 15 seconds to skip
a step, like Ctrl-Shift-C in terminals that copy on it. Ctrl-C or `q` exits
early and saves what was recorded so far, except in the steps that ask for
them. A summary is printed on exit.

Commit the recording. `TestRecordings` replays every recording through twin's
input parsing, and fails if a step that passed when recorded doesn't pass any
more. Steps that failed when recorded are logged, not checked; see them with:

```sh
go test -run TestRecordings -v .
```

Record again when twin starts asking the terminal for something different,
like new kitty keyboard flags, since the old recordings don't show how the
terminal answers that. Not covered, so still test by hand: Ctrl-Z and `fg`,
that the shell is fine after exit, and anything about moor itself.

## Testing twin Changes

`twin-events` shows each event twin reports, like `EventKeyCode KeyDown` or
`EventMouse WheelDown`, along with twin's log messages and the time since the
previous line:

```sh
go run ./cmd/twin-events
```

An escape sequence twin doesn't parse shows up as an `Unhandled terminal
escape sequence` log line. Ctrl-C or `q` exits. Use `-mousemode select` or
`-mousemode scroll` to override twin's mouse mode detection.

Unlike the probe, which shows raw bytes, this shows what twin makes of them.
Test in moor too (below) when a change affects what moor does, like Escape
quitting it.

## Testing twin Changes in moor

Build moor against the local twin with a `go.work` file outside both repos, so
neither repo changes. Assuming checkouts in `~/src/moor` and `~/src/twin`:

```sh
mkdir -p /tmp/moor-work && cd /tmp/moor-work
rm -f go.work && go work init ~/src/moor ~/src/twin
cd ~/src/moor
GOWORK=/tmp/moor-work/go.work go build -o /tmp/moor ./cmd/moor
```

`GOWORK=/tmp/moor-work/go.work go list -m github.com/walles/twin` prints no
version when the local twin is used.

Run it with `--trace`, which prints a log to stderr on exit:

```sh
/tmp/moor --trace ~/src/twin/README.md 2> /tmp/moor-trace.txt
```

In the log, keys show up as `Handling key event`, and scrolling as `Handling
mouse event`. In normal viewing mode, arrow keys and scrolling look the same on
screen, but the search box tells them apart:

1. Type `/twin` and press Enter, so there's a search history.
2. Type `/` again, press Up (`twin` should appear in the box), then Down.
3. Scroll down a bit. Where twin reports scrolling as mouse events, the view
   scrolls and the search box doesn't change. Where it doesn't, scrolling
   moves through the history, like Up and Down.
4. Press Escape, then `q`.

To check that twin turns off application cursor keys, run `printf '\e[?1h\e='`
before starting moor. That's what zsh's `echoti smkx` sends. Up must still
show the history in step 2.
