"""Render a 15-second GIF from a real Lazybrew session with the fixture brew.

On macOS, install Pillow and pyte in a Python virtual environment, build
Lazybrew with `go build -o /tmp/lazybrew-demo .`, then run
`python docs/demo/record.py /tmp/lazybrew-demo`.
"""

import argparse
import fcntl
import os
from pathlib import Path
import pty
import select
import struct
import termios
import time

from PIL import Image, ImageDraw, ImageFont
import pyte

HERE = Path(__file__).resolve().parent
COLS, ROWS = 104, 26
CELL_WIDTH, CELL_HEIGHT = 9, 18
BACKGROUND, FOREGROUND = "#151b23", "#e7edf5"
ANSI = dict(zip(
    ("black", "red", "green", "brown", "blue", "magenta", "cyan", "white"),
    ("293442", "f27c82", "95cf93", "e8c473", "8caeff", "d2a3ed", "81d5dd", "e7edf5"),
))


def color(name, default):
    name = ANSI.get(name.removeprefix("bright"), name)
    return "#" + name if len(name) == 6 else default


def render(screen):
    font = ImageFont.truetype("/System/Library/Fonts/Menlo.ttc", 14)
    bold = ImageFont.truetype("/System/Library/Fonts/Menlo.ttc", 14, index=1)
    image = Image.new("RGB", (COLS * CELL_WIDTH + 24, ROWS * CELL_HEIGHT + 24), BACKGROUND)
    draw = ImageDraw.Draw(image)
    for row in range(ROWS):
        for col in range(COLS):
            char = screen.buffer[row][col]
            x, y = 12 + col * CELL_WIDTH, 12 + row * CELL_HEIGHT
            fg, bg = color(char.fg, FOREGROUND), color(char.bg, BACKGROUND)
            if char.reverse:
                fg, bg = bg, fg
            if bg != BACKGROUND:
                draw.rectangle((x, y, x + CELL_WIDTH - 1, y + CELL_HEIGHT - 1), fill=bg)
            draw.text((x, y), char.data, font=bold if char.bold else font, fill=fg)
            if char.underscore:
                draw.line((x, y + 16, x + CELL_WIDTH - 1, y + 16), fill=fg)
    return image


def record(binary):
    screen = pyte.Screen(COLS, ROWS)
    stream = pyte.ByteStream(screen)
    pid, fd = pty.fork()
    if pid == 0:
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", ROWS, COLS, 0, 0))
        env = dict(os.environ, PATH=f"{HERE}:/usr/bin:/bin", TERM="xterm-256color", COLORTERM="truecolor")
        os.execve(binary, [binary], env)

    def capture(*required):
        deadline = time.monotonic() + 8
        transcript = b""
        while time.monotonic() < deadline:
            if select.select([fd], [], [], 0.05)[0]:
                data = os.read(fd, 65536)
                transcript += data
                if b"\x1b]11;?" in transcript:
                    os.write(fd, b"\x1b]11;rgb:1515/1b1b/2323\x1b\\")
                    transcript = b""
                stream.feed(data)
                continue
            display = "\n".join(screen.display)
            if all(word in display for word in required):
                return render(screen)
        raise RuntimeError(f"Expected {required} on screen:\n" + "\n".join(screen.display))

    try:
        initial = capture("Multi-format archive library")
        os.write(fd, b"G")
        reason = capture("Installed as a dependency", "Show installed dependents")
        os.write(fd, b"D")
        dependents = capture("brew uses --installed zstd", "Completed")
        # Confirm both dependents appear in command output, past the list column.
        if not all(any(name in line[48:] for line in screen.display) for name in ("libarchive", "rsync")):
            raise RuntimeError("The command log did not show both dependents")
        os.write(fd, b"\x1bq")
        initial.save(
            HERE / "installed-dependents.gif", save_all=True,
            append_images=[reason, dependents], duration=[2500, 5000, 7500], loop=0,
        )
    finally:
        os.close(fd)
        os.waitpid(pid, 0)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    record(str(parser.parse_args().binary.resolve()))
