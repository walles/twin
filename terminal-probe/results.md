# Telling Scrolling From Arrow Keys

Goal: in moor, tell mouse wheel / trackpad scrolling apart from arrow key
presses, without enabling mouse tracking (which breaks native select-to-copy).
Improve the terminals where it's possible, don't regress the others. A single
Escape tap must stay a single Escape, moor quits on it.

Data collected with [probe.py](probe.py), on Linux and macOS, both with
a trackpad, all with Alternate Scroll Mode (1007) on, in the alternate screen. Down arrow shown,
Up behaves the same.

"Default" means kitty keyboard protocol off and application cursor keys
(DECCKM, `?1h`) off, which is how twin runs today.

## Results

| Terminal | Default                                         | App cursor keys on      | Kitty flags 2 or 3 (`CSI = 3;1 u`)                                                                  |
| -------- | ----------------------------------------------- | ----------------------- | --------------------------------------------------------------------------------------------- |
| Ghostty 1.4.0 | same: `\x1b[B` for both                         | same: `\x1bOB` for both | **differ**: keys `\x1b[1;1:1B`, scrolling `\x1b[B`                                            |
| foot 1.25.0 | same: `\x1b[B` for both                         | same: `\x1bOB` for both | **differ by timing**: keys `\x1b[B` then a later release, scrolling `\x1b[B\x1b[1;1:3B` in one read |
| kitty 0.45.0 | same: `\x1b[B` for both                         | not tested              | **differ by timing**: like foot                                                               |
| Contour 0.7.0.8982 | **differ**: keys `\x1b[B`, scrolling `\x1bOB`   | same: `\x1bOB` for both | **differ**: keys `\x1b[B`, scrolling `\x1bOB`                                                 |
| Contour 0.8.0.9335 | same: `\x1b[B` for both (from twin-record) | not tested | not tested |
| tmux 3.6 in Ghostty | same: only key presses arrive, scrolling sends nothing | not tested | not supported (no answer to `CSI ? u`) |
| VS Code 1.147.0 (xterm.js) | same: `\x1b[B` for both | not tested | **differ by release**: keys `\x1b[B` then a later release, scrolling `\x1b[B` with no release ever |
| Alacritty 0.16.1 | **differ**: keys `\x1b[B`, scrolling `\x1bOB` | not tested | **differ**: like Contour, keys also get release events |
| xterm 407 | same: `\x1b[B` for both | not tested | not supported (no answer to `CSI ? u`) |
| Konsole 25.12.3 | same: `\x1b[B` for both                         | same: `\x1bOB` for both | not supported (no answer to `CSI ? u`)                                                        |
| Ptyxis 50.1 (VTE 0.84.0) | same: `\x1b[B` for both                         | same: `\x1bOB` for both | not supported (no answer to `CSI ? u`)                                                        |
| iTerm2 3.7.9 (macOS) | same: `\x1b[B` for both | not tested | **differ by release**: like VS Code |
| Terminal.app 2.15 (470.2, macOS 26.6.2) | same: only key presses arrive, scrolling sends nothing | not tested | not supported (no answer to `CSI ? u`) |
| WezTerm 20240203-110809-5046fc22 (macOS), default config | same: `\x1b[B` for both | not tested | not supported (no answer to `CSI ? u`) |
| WezTerm 20240203-110809-5046fc22 (macOS), `enable_kitty_keyboard = true` | same: `\x1b[B` for both | not tested | **differ**: keys `\x1b[1;1B`, scrolling `\x1b[B` |

Not tested yet: Windows Terminal, Warp. GNOME Terminal, Tilix and Terminator
are VTE based like Ptyxis, so probably the same.

## Other Observations

- Application cursor keys never help: scrolling follows DECCKM in every
  terminal tested.
- In Contour 0.7.0, setting either 1007 or DECCKM decides how scrolling is
  encoded, and the last one set wins. `1007h` makes scrolling SS3 arrows,
  `?1l` in the alternate screen makes it CSI arrows. So twin must send `?1l`
  before `1007h`. See
  [Terminal.cpp](https://github.com/contour-terminal/contour/blob/v0.7.0.8982/src/vtbackend/Terminal.cpp#L3408).
  The 0.6.3 source does the same. From 0.8.0, scrolling follows DECCKM like
  in other terminals
  ([Terminal.cpp](https://github.com/contour-terminal/contour/blob/v0.8.0.9335/src/vtbackend/screen/Terminal.cpp#L7244)),
  so keys and scrolling both send `\x1b[B` and can't be told apart. The
  [Contour 0.8.0.9335 recording](recordings/contour-0.8.0.9335-linux.txt)
  confirms this in legacy mode.
- VS Code 1.147.0 on Linux sends Alt-arrows as Ctrl-arrows (`\x1b[1;5A`),
  with or without the kitty protocol, so twin doesn't see them as Alt-arrows.
- Horizontal trackpad scrolling sends nothing in Ghostty with 1007. WezTerm
  turns it into Left and Right arrows.
- iTerm2 honors 1007 even with its "Scroll wheel sends arrow keys when in
  alternate screen mode" setting off.
- Batching doesn't work as a signal. Scrolling comes 1-25 arrows per read,
  every 8-17ms (xterm: always multiples of 5, WezTerm: always exactly 3), but Konsole and kitty (mostly) send one arrow per read, and
  slow scrolling sends one arrow per read everywhere, like key presses.
- Holding a key: one arrow per read, about 30ms apart.
- Query answers:
  - `CSI ? u` (kitty protocol): `\x1b[?0u` from Ghostty, foot, Contour,
    kitty, VS Code, Alacritty, iTerm2 and WezTerm with
    `enable_kitty_keyboard = true`. No answer from Konsole, Ptyxis,
    Terminal.app and default WezTerm.
  - `CSI ? 1007 $ p`: `\x1b[?1007;1$y` from Ghostty, foot, Contour, Alacritty,
    xterm, Ptyxis and iTerm2.
    `\x1b[?1007;0$y` (unknown) from kitty, VS Code and WezTerm, no answer
    from Konsole and Terminal.app. All but Terminal.app still turn scrolling
    into arrows. tmux 3.6 answers neither, and with its
    default settings it doesn't pass scrolling on at all.
- With kitty flag 2:
  - Holding a key repeats as `:1` in Ghostty, `:2` in foot, Contour, kitty
    and iTerm2. WezTerm sends presses and repeats alike as `\x1b[1;1B`, with
    no event type.
  - Ctrl-B press: `\x1b[98;5u` in Ghostty, legacy `\x02` in foot, Contour and
    kitty. So in Ghostty, Ctrl-C is no longer `\x03`.
  - Escape press: `\x1b[27u` in Ghostty and Contour, legacy `\x1b` in foot and
    kitty. In kitty the release was a plain `\x1b` too, 72ms after the press,
    so one Escape tap looks like two. With flags 3 (adding disambiguate),
    kitty sends `\x1b[27u` and `\x1b[27;1:3u` instead, and Ctrl-B becomes
    `\x1b[98;5u`. Arrows and scrolling look the same as with flag 2.
  - With flags 3: iTerm2 sends Escape as `\x1b[27u` and Ctrl-B as
    `\x1b[98;5u`. WezTerm sends Ctrl-B as `\x1b[98;5u`, but the Escape press
    as a legacy `\x1b`, followed by a `\x1b[27;1:3u` release.
  - Other keys, plain letters included, get a `CSI … :3 u` release event.

## Possible Rules for twin

1. An SS3 arrow (`\x1bOB`) means scrolling. twin never enables application
   cursor keys, so real keys never send that form. Fixes Contour 0.7 and
   Alacritty, needs no protocol change, no other terminal tested is affected.
2. Where `CSI ? u` says the kitty protocol is supported, enable flags 7
   (disambiguate + event types + alternate keys; flag 2 alone breaks Escape
   in kitty, and without flag 4 Ctrl-C doesn't work on non-Latin layouts),
   and:
   - An arrow with a modifier parameter (`\x1b[1;1B`, `\x1b[1;1:1B`,
     `\x1b[1;1:2B`) is a key press (Ghostty and WezTerm presses, repeats
     everywhere).
   - A press followed by its own release in the same read is scrolling (foot,
     kitty).
   - A plain arrow with nothing after it is scrolling in Ghostty and WezTerm,
     and either in VS Code and iTerm2. Every real key press gets a release event though, and
     scrolling never gets a separate one. So treat the press as today (scroll
     immediately), and when its release arrives, report it, so moor can do
     keyboard-only actions on release. Costs about 100ms latency for those
     actions only, and needs no per-terminal learning.
   Except in Contour, Alacritty and VS Code, which send no kitty base layout
   key, so flag 4 can't fix Ctrl-C on non-Latin layouts there. See step 2 of
   the implementation plan.
3. Everything else is unknown, and moor keeps today's behavior.

Rule 2 requires twin to parse `CSI … u` for Ctrl keys and Escape, and to drop
release events for all other keys. In WezTerm, a legacy `\x1b` Escape press
is followed by a `CSI 27;1:3 u` release, which must be dropped, not read as a
second Escape. Any gap in that is a regression in kitty
protocol terminals.

## Implementation Plan

Each step can ship on its own, and they go from cheap and safe to invasive.

1. Done in 7ac174c: SS3 arrows (`\x1bOA` to `\x1bOD`) are reported as mouse
   wheel events, sideways included. Application cursor keys and application
   keypad mode are turned off when entering the alternate screen, since other
   programs, like zsh with `echoti smkx`, can leave them on.
   Tested in moor on macOS: arrow keys work after `echoti smkx` in iTerm2,
   where scrolling still arrives as arrow keys, as expected.
   Tested in moor in Alacritty 0.16.1 and Contour 0.7.0.8982 on Linux, with
   and without `echoti smkx`: scrolling arrives as mouse events, and arrow
   keys still work. Contour needed `1007h` to be sent after `?1l`, see
   "Other Observations".
2. Kitty protocol plumbing, with no visible change: when `CSI ? u` gets an
   answer, enable flags 7. Parse `CSI … u` for Escape and Ctrl keys, using
   the base layout key from flag 4 for Ctrl, drop all release events, and
   reset the flags on exit and suspend. Any gap here breaks keys in kitty
   protocol terminals, so test in all of them.

   Status, on branch `johan/kitty-keyboard`: implemented, and recorded with
   [twin-record](README.md#recording-a-terminal) on macOS with flags 7 in
   iTerm2 3.7.9 (Swedish and Ukrainian layouts), WezTerm
   20240203-110809-5046fc22 with `enable_kitty_keyboard = true`, kitty
   0.48.2, Ghostty 1.3.1 and Terminal.app 2.15, and on Linux in Ghostty
   1.4.0, foot 1.25.0, kitty 0.45.0, Contour 0.8.0.9335, Alacritty 0.16.1,
   VS Code 1.148.0 and Konsole 25.12.3 (no kitty protocol support, so
   legacy mode), see
   [recordings/](recordings/). All pass except:
   - WezTerm sends Delete as `'\b'` (Ctrl-H) instead of `\x1b[3~`, a known
     WezTerm bug, closed as not planned
     ([#4785](https://github.com/wez/wezterm/issues/4785)). Any kitty
     protocol program gets the same.
   - Terminal.app sends Option-Up and Option-Down as plain Up and Down by
     default. Its Option-Left and Option-Right are `ESC b` and `ESC f`,
     which twin now reports as Alt-Left and Alt-Right.
   - Ctrl-Shift-C is skipped in WezTerm, kitty, foot, Alacritty and VS Code,
     which copy on it.
   - Contour sends no kitty base layout key, so with a non-Latin layout
     Ctrl-С can't be told from other keys
     ([contour#2435](https://github.com/contour-terminal/contour/issues/2435)).
     Twin therefore doesn't enable the kitty protocol in Contour
     (`TERM_PROGRAM=contour`), where legacy mode sends `^C` for it. In
     legacy mode, Contour sends Ctrl-Shift-C as a plain `C`. Its
     `down-hold` step failed only because the key was held too briefly.
   - Alacritty also sends no kitty base layout key, since winit doesn't
     provide it
     ([winit#2678](https://github.com/rust-windowing/winit/issues/2678)).
     Twin doesn't enable the kitty protocol there either
     (`ALACRITTY_WINDOW_ID`), and legacy mode sends `^C` for Ctrl-С.
   - VS Code also sends no kitty base layout key, since xterm.js doesn't
     ([xterm.js#5882](https://github.com/xtermjs/xterm.js/issues/5882)).
     Twin doesn't enable the kitty protocol there either
     (`TERM_PROGRAM=vscode`), and legacy mode sends `^C` for Ctrl-С. VS
     Code's default keybindings send Alt-arrows as Ctrl-arrows on purpose
     ([vscode#190629](https://github.com/microsoft/vscode/issues/190629)),
     so both Alt-arrow steps are skipped.

   Contour, Alacritty and VS Code are detected by environment variables,
   which usually don't reach a remote host over ssh. There, they get the
   kitty protocol, and Ctrl keys on non-Latin layouts don't work. Possible
   follow-up: ask the terminal for its name with XTVERSION (`CSI > 0 q`)
   and wait for the answer before enabling the kitty protocol. Run probe.py
   first to see which of the three terminals answer it.

   Tested by hand, since twin-record can't: Ctrl-Z and `fg`, the shell
   after exit, and moor (see README.md), with and without
   `printf '\e[?1h\e='` first. On Linux, twin-events in Ghostty 1.4.0
   (kitty protocol) and Konsole 25.12.3 (legacy), and moor in Ghostty. On
   macOS, all of it in iTerm2 3.7.9 (kitty protocol) and Terminal.app 2.15
   (legacy). In moor, scrolling moved through the search history in iTerm2,
   which sends it as plain arrows, see step 4. Terminal.app scrolled the
   view, since twin uses mouse tracking there.

   The iTerm2 Ukrainian layout recording predates the `alt-left-right` step.
   It isn't recorded again, since only its Ctrl and letter steps differ from
   the Swedish layout one.

   Earlier manual testing, with flags 3: with twin-events on Linux in
   Ghostty, foot, kitty, Contour, Alacritty and VS Code: Escape, arrows
   (tapped and held), Alt-arrows, PgUp/PgDn, Home/End, Delete, Backspace,
   Enter and letters work, releases don't show up, Ctrl-Z and `fg` work,
   Ctrl-C and `q` exit, and the shell is fine afterwards. Scrolling still
   arrived as mouse events in Contour (version not noted) and Alacritty.
   Contour 0.8 in legacy mode, which twin now uses there, sends scrolling as
   plain arrows, see "Other Observations". Konsole, without kitty
   protocol support, works as before. Tested in moor in Ghostty.
3. Rule 2 for terminals where the encoding tells keys from scrolling:
   report scrolling as mouse wheel events. Needs no moor changes.

   The table above was probed with flags 2 or 3. The `scroll-down` steps in
   the twin-record recordings show how it looks with flags 7:
   - Ghostty and WezTerm send presses with a modifier parameter
     (`\x1b[1;1:1B`, `\x1b[1;1B`), and scrolling as plain `\x1b[B`.
   - foot now sends presses as `\x1b[1;1:1B` too, but scrolling as the same
     press with its release in one read. kitty sends both presses and
     scrolling as plain `\x1b[B`, scrolling with its release in the same
     read. So in both, only timing tells them apart, and they go with
     iTerm2 in step 4 instead.

   Status, on branch `johan/kitty-scrolling`: once an unmodified arrow press
   arrives with a modifier parameter, plain arrows are reported as mouse
   wheel events. Before that, they are arrow keys, like before. If a plain
   arrow reported as scrolling gets a release event, it was a key press
   after all, and plain arrows are arrow keys for the rest of the session.

   Tested by hand on macOS with twin-events and moor (the search box test in
   README.md): in Ghostty 1.4.0 and WezTerm 20240203-110809-5046fc22 with
   `enable_kitty_keyboard = true`, scrolling arrives as mouse wheel events
   after the first arrow key press, sideways too in WezTerm, and arrow keys
   still work. In iTerm2 3.7.9, scrolling still arrives as arrow keys.

   The kitty keyboard protocol spec says nothing about how 1007 scrolling is
   encoded, and treats `\x1b[B` and `\x1b[1;1:1B` as the same press. So this
   relies on how Ghostty and WezTerm happen to work, not on the spec. If they
   change, the release check above falls back to today's behavior.

   With Caps Lock or Num Lock on, the kitty protocol may add them to the
   modifier parameter, like `\x1b[1;129:1B`, and detection then never
   switches on. Scrolling then works like before. Not seen in practice, so
   not handled. Handling it would make iTerm2 and kitty spell out their
   presses while a lock key is on, which needs testing first.
4. Release based detection for iTerm2, kitty and foot, where a real key
   press gets its release event in a later read, and scrolling gets either
   no release or one in the same read. VS Code works like iTerm2, but twin
   doesn't enable the kitty protocol there until xterm.js sends base layout
   keys. Needs a new twin event and moor changes. Decide after steps 1-3
   have shipped.
