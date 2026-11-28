# Terminal Probe Handover

For continuing the scrolling vs arrow keys investigation on another machine,
for example macOS with iTerm2 and Terminal.app. Read
`terminal-probe-results.md` first, it has the goal, the results so far and the
proposed rules.

## How the Probe Works

`terminal-probe.py` runs in the terminal under test. It needs only Python 3,
no packages.

```sh
python3 scripts/terminal-probe.py
```

- Every read from the terminal is appended to `/tmp/terminal-probe/log.txt`,
  with a timestamp and the time since the previous line.
- Control it by appending lines to `/tmp/terminal-probe/commands`:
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
  >> /tmp/terminal-probe/commands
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

Add the results to the table in `terminal-probe-results.md`.

## macOS Specifics

- iTerm2: has a setting for sending arrow keys on scroll in the alternate
  screen, and supports the kitty protocol in recent versions. Note the
  version and settings.
- Terminal.app: twin's `terminalHasArrowKeysEmulation()` says it's better off
  with mouse tracking, so it may not turn scrolling into arrows at all. Step 2
  shows whether it does.
- Note whether the scrolling was done with a trackpad or a mouse wheel.
