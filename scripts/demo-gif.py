#!/usr/bin/env python3
"""Render docs/demo.gif from examples/demo/transcript.txt.

Adapted from throwline's scripts/demo-gif.py (same owner). A maintainer tool, not run in CI. It
needs Python 3 and Pillow (pip install Pillow), and a monospaced font: Menlo on macOS, DejaVu Sans
Mono on Linux, or one named with --font.

    python3 scripts/demo-gif.py                      # writes docs/demo.gif
    python3 scripts/demo-gif.py --frames FILE        # also writes the text of every frame to FILE

It reads only the transcript. Every line it draws is a slice of a transcript line: the scenes
below name the first and last transcript line number of each block they show, a command is typed
out one piece at a time, a tab is shown as spaces to the next 8-column stop, and a line longer than
the window wraps as it would in a terminal. The window has no title text. After rendering, the
script checks that every row of every frame occurs in the transcript, and stops with an error if
one does not.

Run it after the transcript changes (and update SCENES if its line numbers moved):
    bash examples/demo/run.sh > examples/demo/transcript.txt && python3 scripts/demo-gif.py
"""

import argparse
import os
import re
import sys

from PIL import Image, ImageDraw, ImageFont

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TRANSCRIPT = os.path.join(ROOT, "examples", "demo", "transcript.txt")
OUT = os.path.join(ROOT, "docs", "demo.gif")

WIDTH, HEIGHT = 800, 450
FONT_SIZE = 13
LINE_HEIGHT = 17
PAD_X, PAD_TOP, BAR = 14, 10, 26

BG = (24, 26, 33)
BAR_BG = (44, 47, 56)
TEXT = (214, 218, 226)
DIM = (140, 148, 162)
PROMPT = (126, 211, 138)
HINT = (240, 200, 110)
HEAD = (255, 255, 255)
DOTS = [(237, 106, 94), (245, 191, 79), (98, 197, 84)]

# Each scene clears the screen and shows blocks of transcript lines, given by their first and last
# line numbers (1-based, both included, as `grep -n '' examples/demo/transcript.txt` prints them). A
# blank row separates the blocks of a scene. The first line of every scene must be a step heading,
# so a transcript that moved under these numbers stops the script instead of drawing the wrong lines.
SCENES = [
    [(2, 18)],    # Step 1: the slip, before (standard flag package) and after (cfgcheck)
    [(20, 41)],   # Step 2: the same slip with --json; the JSON up to the write value
    [(55, 69)],   # Step 3: the slip in the file and its finding line
    [(71, 85)],   # Step 4: the fix from the JSON's place and write value; done
    [(87, 93)],   # Step 5: a limit; could not tell
    [(101, 106)],  # What happened
]

TYPE_STEP = 5  # characters typed per frame
TYPE_MS = 30
PROMPT_MS = 200  # the prompt before a command is typed
ENTER_MS = 250  # the typed command before its output
OUTPUT_MS = 500  # output lines appear at once; this is the pause after them
HINT_MS = 1800  # the pause after a finding line or a last line
END_MS = 1500  # the pause at the end of a scene, unless it ends with a key line


def find_font(path):
    candidates = [path] if path else [
        "/System/Library/Fonts/Menlo.ttc",
        "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
    ]
    for c in candidates:
        if c and os.path.exists(c):
            return ImageFont.truetype(c, FONT_SIZE)
    sys.exit("demo-gif: name a monospaced font with --font; none of the default fonts was found")


def blocks_for(lines, scene):
    out = []
    for first, last in scene:
        if not (1 <= first <= last <= len(lines)):
            sys.exit(f"demo-gif: update SCENES; lines {first} to {last} are not in the transcript")
        out.append(lines[first - 1:last])
    head = out[0][0]
    if not (head.startswith("Step ") or head == "What happened"):
        sys.exit(f"demo-gif: update SCENES; line {scene[0][0]} is not a step heading: {head!r}")
    return out


def wrap(line, cols):
    if line == "":
        return [""]
    return [line[k:k + cols] for k in range(0, len(line), cols)]


def colour(line):
    if line.startswith("$ "):
        return PROMPT
    if is_key_line(line):
        return HINT
    if line.startswith("Step ") or line == "What happened":
        return HEAD
    if line.startswith("(exit "):
        return DIM
    return TEXT


class Screen:
    def __init__(self, font):
        self.font = font
        self.cols = int((WIDTH - 2 * PAD_X) // font.getlength("M"))
        self.rows_max = (HEIGHT - BAR - PAD_TOP * 2) // LINE_HEIGHT
        self.lines = []  # (text, colour) per transcript line on screen, not yet wrapped
        self.frames = []  # (image, duration ms, rows drawn)
        self.held = []  # the last frame of each scene

    def rows(self):
        rows = []
        for text, col in self.lines:
            for part in wrap(text, self.cols):
                rows.append((part, col))
        return rows[-self.rows_max:]

    def frame(self, ms, cursor=False):
        img = Image.new("RGB", (WIDTH, HEIGHT), BG)
        d = ImageDraw.Draw(img)
        d.rectangle([0, 0, WIDTH, BAR], fill=BAR_BG)
        for k, c in enumerate(DOTS):
            x = 14 + k * 20
            d.ellipse([x, 8, x + 11, 19], fill=c)
        rows = self.rows()
        y = BAR + PAD_TOP
        for text, col in rows:
            d.text((PAD_X, y), text, font=self.font, fill=col)
            y += LINE_HEIGHT
        if cursor and rows:
            last = rows[-1][0]
            x = PAD_X + self.font.getlength(last)
            d.rectangle([x + 1, y - LINE_HEIGHT + 2, x + 8, y - 2], fill=TEXT)
        self.frames.append((img, ms, [t for t, _ in rows]))


def is_key_line(line):
    # A finding line ends with its code in brackets; a last line names the exit status.
    return bool(re.search(r" \[[a-z0-9-]+\]$", line)) or bool(re.match(r"cfgcheck: .*\(exit [0-9]\)$", line))


def render(lines, font):
    s = Screen(font)
    s.frame(500)
    for scene in SCENES:
        s.lines = []
        last_ms = 0
        for n, block in enumerate(blocks_for(lines, scene)):
            if n > 0:
                s.lines.append(("", TEXT))
            pending = []
            for line in block:
                if line.startswith("$ "):
                    if pending:
                        s.lines += pending
                        pending = []
                        s.frame(OUTPUT_MS)
                    s.lines.append(("$ ", PROMPT))
                    s.frame(PROMPT_MS, cursor=True)
                    for k in range(2 + TYPE_STEP, len(line) + TYPE_STEP, TYPE_STEP):
                        s.lines[-1] = (line[:k], PROMPT)
                        s.frame(TYPE_MS, cursor=True)
                    s.frame(ENTER_MS)
                    last_ms = ENTER_MS
                else:
                    pending.append((line, colour(line)))
                    if is_key_line(line):
                        s.lines += pending
                        pending = []
                        s.frame(HINT_MS)
                        last_ms = HINT_MS
            if pending:
                s.lines += pending
                s.frame(OUTPUT_MS)
                last_ms = OUTPUT_MS
        if last_ms != HINT_MS:
            s.frame(END_MS)
        s.held.append(s.frames[-1][0])
    return s


def check(frames, lines):
    bad = []
    for n, (_, _, rows) in enumerate(frames):
        for r in rows:
            if r and not any(r in line for line in lines):
                bad.append((n, r))
    return bad


def main():
    ap = argparse.ArgumentParser(description="Render docs/demo.gif from examples/demo/transcript.txt.")
    ap.add_argument("--out", default=OUT, help="the GIF to write (default docs/demo.gif)")
    ap.add_argument("--font", help="a monospaced TrueType font file")
    ap.add_argument("--frames", help="also write the text of every frame to this file")
    args = ap.parse_args()

    with open(TRANSCRIPT, encoding="utf-8") as f:
        # Tabs are shown as a terminal shows them, with stops every 8 columns.
        lines = [line.expandtabs(8) for line in f.read().split("\n")]
    s = render(lines, find_font(args.font))

    bad = check(s.frames, lines)
    if bad:
        for n, r in bad[:20]:
            print(f"demo-gif: frame {n} draws text that is not in the transcript: {r!r}", file=sys.stderr)
        sys.exit("demo-gif: FAILED: fix the renderer; the GIF was not written")

    if args.frames:
        with open(args.frames, "w", encoding="utf-8") as f:
            for n, (_, ms, rows) in enumerate(s.frames):
                f.write(f"--- frame {n} ({ms} ms)\n")
                for r in rows:
                    f.write(r + "\n")

    # One palette for every frame, taken from the last frame of each scene, so colours do not shift.
    held = s.held
    sheet = Image.new("RGB", (WIDTH, HEIGHT * len(held)))
    for k, im in enumerate(held):
        sheet.paste(im, (0, HEIGHT * k))
    palette = sheet.quantize(colors=48, dither=Image.Dither.NONE)
    images = [im.quantize(palette=palette, dither=Image.Dither.NONE) for im, _, _ in s.frames]
    images[0].save(args.out, save_all=True, append_images=images[1:],
                   duration=[ms for _, ms, _ in s.frames], loop=0, optimize=True, disposal=1)
    total = sum(ms for _, ms, _ in s.frames) / 1000
    size = os.path.getsize(args.out)
    print(f"demo-gif: wrote {os.path.relpath(args.out, ROOT)}: {len(images)} frames, "
          f"{total:.1f} s, {size // 1024} KiB; every row of every frame occurs in the transcript")


if __name__ == "__main__":
    main()
