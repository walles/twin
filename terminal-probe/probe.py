#!/usr/bin/env python3
"""
Log raw terminal input to a file, for figuring out how a terminal behaves.

Run it in the terminal under test:

    python3 terminal-probe/probe.py

Every read from the terminal is appended to LOG, with a timestamp and the time
since the previous read.

Another process (like Claude) controls it by appending lines to COMMANDS:

    say <text>      Show an instruction on screen, and log it
    send <bytes>    Write to the terminal, Python escapes allowed: send \\x1b[>3u
    clear           Clear the on-screen read history
    quit            Exit

Press Ctrl-C to exit. That works both as a plain \\x03 and as the kitty
keyboard protocol's \\x1b[99;5u.

On startup it enters the alternate screen with Alternate Scroll Mode (1007)
enabled, the way twin does.
"""

import codecs
import os
import select
import shutil
import signal
import sys
import termios
import time
import tty

# Inside the repo and gitignored. Unlike a fixed path in /tmp, other users
# can't create or write to it.
DIR = os.path.join(os.path.dirname(os.path.abspath(__file__)), "tmp")
LOG = os.path.join(DIR, "log.txt")
COMMANDS = os.path.join(DIR, "commands")

SETUP = "\x1b[?1049h\x1b[?25l\x1b[?1007h"
RESET = (
    "\x1b[=0;1u"  # kitty keyboard protocol flags to 0 on this screen
    "\x1b[?1000l\x1b[?1002l\x1b[?1003l\x1b[?1006l\x1b[?1007l"
    "\x1b[?25h\x1b[?1049l"
)


class Probe:
    def __init__(self, log):
        self.log = log
        self.last_time = None
        self.instruction = "Waiting for instructions"
        self.lines = []
        self.resized = False

    def record(self, kind, text, show=True):
        now = time.time()
        stamp = time.strftime("%H:%M:%S", time.localtime(now)) + f".{int(now * 1000) % 1000:03d}"
        delta = "" if self.last_time is None else f"+{(now - self.last_time) * 1000:.1f}ms"
        self.last_time = now
        line = f"{stamp} {delta:>11} {kind:<4} {text}"
        self.log.write(line + "\n")
        self.log.flush()
        if show:
            self.lines.append(line)
            del self.lines[:-1000]

    def draw(self):
        width, height = shutil.get_terminal_size()
        out = ["\x1b[H\x1b[2J", "\x1b[7m", self.instruction[:width].ljust(width), "\x1b[m"]
        out.append(f"\r\n\x1b[2mLogging to {LOG}, Ctrl-C exits\x1b[m"[: width + 20])
        for line in self.lines[-(height - 3):]:
            out.append("\r\n" + line[:width])
        os.write(sys.stdout.fileno(), "".join(out).encode())

    def handle_command(self, line):
        verb, _, arg = line.partition(" ")
        if verb == "say":
            self.instruction = arg
            self.record("say", arg)
        elif verb == "send":
            data = codecs.decode(arg, "unicode_escape")
            self.record("out", repr(data))
            os.write(sys.stdout.fileno(), data.encode("latin-1"))
        elif verb == "clear":
            self.lines.clear()
        elif verb == "quit":
            self.record("note", "quit command")
            return False
        elif verb:
            self.record("note", f"unknown command {line!r}")
        return True


def main():
    os.makedirs(DIR, exist_ok=True)
    # Ignore commands written before this run
    open(COMMANDS, "w").close()
    commands = open(COMMANDS)

    fd = sys.stdin.fileno()
    saved = termios.tcgetattr(fd)
    with open(LOG, "a") as log:
        probe = Probe(log)
        probe.record("note", f"=== start, TERM={os.environ.get('TERM')} TERM_PROGRAM={os.environ.get('TERM_PROGRAM')}")

        def on_resize(_signum, _frame):
            probe.resized = True

        signal.signal(signal.SIGWINCH, on_resize)

        tty.setraw(fd)
        os.write(sys.stdout.fileno(), SETUP.encode())
        probe.record("out", repr(SETUP))
        try:
            running = True
            while running:
                probe.draw()
                try:
                    ready, _, _ = select.select([fd], [], [], 0.05)
                except InterruptedError:
                    ready = []

                if probe.resized:
                    probe.resized = False
                    width, height = shutil.get_terminal_size()
                    probe.record("note", f"resized to {width}x{height}")

                if ready:
                    data = os.read(fd, 4096)
                    probe.record("in", repr(data)[1:])
                    if data == b"\x03" or data.startswith(b"\x1b[99;5u"):
                        running = False

                for line in commands.readlines():
                    if not probe.handle_command(line.rstrip("\n")):
                        running = False
        finally:
            os.write(sys.stdout.fileno(), RESET.encode())
            termios.tcsetattr(fd, termios.TCSAFLUSH, saved)
            probe.record("note", "=== exit", show=False)


if __name__ == "__main__":
    main()
