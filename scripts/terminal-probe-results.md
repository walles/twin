# Telling Scrolling From Arrow Keys

Goal: in moor, tell mouse wheel / trackpad scrolling apart from arrow key
presses, without enabling mouse tracking (which breaks native select-to-copy).
Improve the terminals where it's possible, don't regress the others.

Data collected with `scripts/terminal-probe.py`, on Linux with a trackpad, all
with Alternate Scroll Mode (1007) on, in the alternate screen. Down arrow shown,
Up behaves the same.

"Default" means kitty keyboard protocol off and application cursor keys
(DECCKM, `?1h`) off, which is how twin runs today.

## Results

| Terminal | Default                                         | App cursor keys on      | Kitty flag 2 (`CSI = 2;1 u`)                                                                  |
| -------- | ----------------------------------------------- | ----------------------- | --------------------------------------------------------------------------------------------- |
| Ghostty  | same: `\x1b[B` for both                         | same: `\x1bOB` for both | **differ**: keys `\x1b[1;1:1B`, scrolling `\x1b[B`                                            |
| foot     | same: `\x1b[B` for both                         | same: `\x1bOB` for both | **differ by timing**: keys `\x1b[B` then a later release, scrolling `\x1b[B\x1b[1;1:3B` in one read |
| kitty    | same: `\x1b[B` for both                         | not tested              | **differ by timing**: like foot                                                               |
| Contour  | **differ**: keys `\x1b[B`, scrolling `\x1bOB`   | same: `\x1bOB` for both | **differ**: keys `\x1b[B`, scrolling `\x1bOB`                                                 |
| Konsole  | same: `\x1b[B` for both                         | same: `\x1bOB` for both | not supported (no answer to `CSI ? u`)                                                        |
| Ptyxis   | same: `\x1b[B` for both                         | same: `\x1bOB` for both | not supported (no answer to `CSI ? u`)                                                        |

Not tested yet: VS Code (xterm.js), Alacritty, WezTerm (with and without
`enable_kitty_keyboard = true`), xterm, tmux inside a kitty protocol terminal,
iTerm2, Terminal.app, Windows Terminal. GNOME Terminal, Tilix and Terminator
are VTE based like Ptyxis, so probably the same.

## Other Observations

- Application cursor keys never help: scrolling follows DECCKM in every
  terminal tested.
- Horizontal trackpad scrolling sends nothing in Ghostty with 1007.
- Batching doesn't work as a signal. Scrolling comes 1-25 arrows per read,
  every 8-17ms, but Konsole and kitty (mostly) send one arrow per read, and
  slow scrolling sends one arrow per read everywhere, like key presses.
- Holding a key: one arrow per read, about 30ms apart.
- Query answers:
  - `CSI ? u` (kitty protocol): `\x1b[?0u` from Ghostty, foot, Contour and
    kitty. No answer from Konsole and Ptyxis.
  - `CSI ? 1007 $ p`: `\x1b[?1007;1$y` from Ghostty, foot, Contour and Ptyxis.
    `\x1b[?1007;0$y` (unknown) from kitty, no answer from Konsole. Both still
    turn scrolling into arrows.
- With kitty flag 2:
  - Holding a key repeats as `:1` in Ghostty, `:2` in foot, Contour and kitty.
  - Ctrl-B press: `\x1b[98;5u` in Ghostty, legacy `\x02` in foot, Contour and
    kitty. So in Ghostty, Ctrl-C is no longer `\x03`.
  - Escape press: `\x1b[27u` in Ghostty and Contour, legacy `\x1b` in foot and
    kitty. In kitty the release was a plain `\x1b` too, 72ms after the press,
    so one Escape tap looks like two.
  - Other keys, plain letters included, get a `CSI … :3 u` release event.

## Possible Rules for twin

1. An SS3 arrow (`\x1bOB`) means scrolling. twin never enables application
   cursor keys, so real keys never send that form. Fixes Contour, needs no
   protocol change, no other terminal tested is affected.
2. Where `CSI ? u` says the kitty protocol is supported, enable flag 2, and:
   - An arrow with `:1` or `:2` is a key press.
   - A press followed by its own release in the same read is scrolling (foot,
     kitty).
   - A plain arrow with nothing after it is a key press in foot, kitty and
     Contour, but scrolling in Ghostty. Unknown until twin has seen an arrow
     key press with `:1`, after which plain arrows mean scrolling.
3. Everything else is unknown, and moor keeps today's behavior.

Rule 2 requires twin to parse `CSI … u` for Ctrl keys and Escape, and to drop
release events for all keys, including kitty's plain `\x1b` Escape release.
Any gap in that is a regression in kitty protocol terminals.
