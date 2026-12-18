#!/usr/bin/env python3
"""Open every row of the list in a real pseudo-terminal and print each screen as a person would see it.

Usage: screens.py CATALYST [COLS ROWS]

It only opens screens and goes back, so it changes nothing. It fails when a screen shows a stack trace, when a screen
other than home loses its way back, or when the list does not come back after Esc. CI runs it on macOS, where nobody
on the project can look at the screens by hand. It needs pyte, which draws the terminal in memory.
"""
import fcntl
import os
import pty
import select
import struct
import sys
import termios
import time

import pyte

binary = sys.argv[1]
cols, rows = (int(sys.argv[2]), int(sys.argv[3])) if len(sys.argv) > 3 else (100, 45)
FRAME_START, FRAME_END = b"\x1b[?2026h", b"\x1b[?2026l"
SPINNER = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
KEYS = {"down": b"\x1b[B", "up": b"\x1b[A", "right": b"\x1b[C", "left": b"\x1b[D", "enter": b"\r", "esc": b"\x1b"}


class Term:
    def __init__(self):
        self.screen = pyte.Screen(cols, rows)
        self.stream = pyte.ByteStream(self.screen)
        # The list paints each frame inside synchronized-output marks, which real terminals hold until the frame is
        # whole. pyte does not, and a Mac pty splits a frame across reads, so the screen is copied only between frames.
        self.in_frame, self.last_whole, self.tail = False, None, b""
        self.pid, self.fd = pty.fork()
        if self.pid == 0:
            os.environ.update({"TERM": "xterm-256color", "COLUMNS": str(cols), "LINES": str(rows)})
            os.execv(binary, [binary])
        fcntl.ioctl(self.fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))

    def pump(self, seconds):
        end = time.time() + seconds
        while time.time() < end:
            ready, _, _ = select.select([self.fd], [], [], 0.05)
            if ready:
                try:
                    data = os.read(self.fd, 65536)
                except OSError:
                    return
                self.stream.feed(data)
                # A mark can be split across two reads, so the end of the last read is searched too. It is one byte
                # shorter than a mark, so it never holds a whole one that was already counted.
                seen = self.tail + data
                self.tail = seen[-(len(FRAME_END) - 1):]
                opened, closed = seen.rfind(FRAME_START), seen.rfind(FRAME_END)
                if opened > closed:
                    self.in_frame = True
                elif closed >= 0:
                    self.in_frame = False
                if not self.in_frame:
                    self.last_whole = [l.rstrip() for l in self.screen.display]

    def press(self, *keys, wait=2.5):
        for k in keys:
            os.write(self.fd, KEYS.get(k, k.encode()))
            self.pump(0.3)
        self.pump(wait)

    def lines(self):
        if self.in_frame and self.last_whole is not None:
            return self.last_whole
        return [l.rstrip() for l in self.screen.display]

    def settle(self, limit=90):
        """Wait until the screen is done: no spinner, and the key bar drawn at the bottom, which comes last."""
        end = time.time() + limit
        while time.time() < end:
            shown = [l for l in self.lines() if l.strip()]
            busy = any(c in "\n".join(shown) for c in SPINNER)
            if shown and not busy and ("exit" in shown[-1] or "back" in shown[-1] or "cancel" in shown[-1]):
                break
            self.pump(0.5)
        self.pump(0.5)

    def close(self):
        try:
            for _ in range(2):
                os.write(self.fd, b"\x03")
                self.pump(0.4)
        except OSError:
            pass  # it has already exited


def show(title, lines):
    print("=====", title)
    for l in lines:
        if l.strip():
            print(l)


def row_names(lines):
    """The labels of the home list: the lines between the header and the key bar that start with a label column."""
    names = []
    for l in lines:
        body = l[4:]
        if l[:4].strip() in ("", "▌") and body[:1].isalpha() and "  " in body:
            names.append(body.split("  ")[0].strip())
    return names


def current(lines):
    """The row the cursor is on."""
    for l in lines:
        if l[:4].strip() == "▌" and l[4:5].isalpha():
            return l[4:].split("  ")[0].strip()
    return ""


# Rows that act on a yes (Update replaces the program, Uninstall removes it) are passed over, never opened.
SKIP = {"Update", "Uninstall", "Old app"}


def open_rows(t, names):
    """Opens every row of the tab that is showing, one after another, and comes back with Esc each time."""
    opened = set()
    for _ in names:
        name = current(t.lines())
        if not name or name in opened:
            break  # back at the top: every row that can open has been opened
        opened.add(name)
        if name in SKIP:
            t.press("down", wait=0.5)
            continue
        t.press("enter", wait=2)
        t.settle(limit=20)
        screen = t.lines()
        if screen and not any(w in ([l for l in screen if l.strip()] or [""])[-1] for w in ("back", "cancel", "exit")):
            # A screen waiting for typed text, such as Explain asking for an error: Enter with nothing typed, as a person
            # would, and its result comes with a way back.
            t.press("enter", wait=1)
            t.settle()
            screen = t.lines()
        show(name, screen)
        text = "\n".join(screen)
        if "goroutine " in text or "panic:" in text:
            problems.append(name + ": a stack trace")
        bar = [l for l in screen if l.strip()][-1]
        if "back" not in bar and "cancel" not in bar:
            problems.append(name + ": the key bar has no way back: " + bar.strip())
        t.press("esc")
        t.settle()
        if current(t.lines()) != name:
            problems.append(name + ": Esc did not return to the list")
            show("after Esc from " + name, t.lines())
            return opened, False
        t.press("down", wait=0.5)
    return opened, True


problems = []
t = Term()
t.pump(4)
home = t.lines()
show("home", home)
# Catalyst opens on Home: a summary that is read, not chosen, and on a Mac with the desktop Kit a row that shows or
# hides it. That row changes the machine, so it is never pressed here. The walk starts on the next tab.
home_rows = row_names(home)
if "Health" not in home_rows:
    problems.append("Home did not show its summary (rows found: %s)" % row_names(home))
t.press("right", wait=0.8)
if "Clean" not in row_names(t.lines()):
    problems.append("the tab after Home is not Clean up (rows found: %s)" % row_names(t.lines()))
# The rest of the home screen is tabs: open every row of one, then Right moves to the next, until Home comes round.
seen_tabs, everything, ok = [], [], True
while ok and len(seen_tabs) < 8:
    names = row_names(t.lines())
    if not names or (seen_tabs and names == seen_tabs[0]) or "Health" in names:  # Home: no other tab has a row called Health, and Home's lines change as commands run
        break
    seen_tabs.append(names)
    everything += names
    opened, ok = open_rows(t, names)
    missing = [n for n in names if n not in opened and n != "Undo" and n not in SKIP]
    if missing:
        problems.append("never reached: " + ", ".join(missing))
    t.press("right", wait=0.8)
if len(seen_tabs) < 2:
    problems.append("Right did not move to another tab")
for row in ("Doctor", "Clean", "Ports", "Settings"):
    if row not in everything:
        problems.append(row + " is in no tab")
t.close()
for p in problems:
    print("PROBLEM", p)
sys.exit(1 if problems else 0)
