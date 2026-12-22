"""Render the terminal demo: docs/demo.gif, docs/demo.tr.gif and the MP4
versions for the website.

The text is not written by hand. TestDemoOutput (internal/cmd/demo_test.go)
runs the real commands on an example PC; this script only types and draws the
result. Needs Go, Python 3.10+, Pillow, ffmpeg and a monospace font.

    python scripts/demo/render_gif.py
    python scripts/demo/render_gif.py preview DIR   # a few stills instead
"""
from __future__ import annotations

import os
import re
import subprocess
import sys
import tempfile
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

ROOT = Path(__file__).resolve().parent.parent.parent
W, H = 1200, 720
BAR, PAD, SIZE, LINE = 40, 26, 19, 27
ROWS = (H - BAR - 2 * 16) // LINE
FPS = 25

# Colors of ducksafe.yesoftware.dev
BG, TOP, TEXT, FAINT = (11, 15, 20), (18, 25, 34), (205, 214, 226), (118, 130, 148)
WHITE, YELLOW = (255, 255, 255), (255, 201, 60)
ANSI = {
    "31": (243, 139, 168), "91": (243, 139, 168), "32": (166, 227, 161), "92": (166, 227, 161),
    "33": (249, 226, 175), "93": (249, 226, 175), "34": (137, 180, 250), "94": (137, 180, 250),
    "35": (203, 166, 247), "95": (203, 166, 247), "36": (94, 234, 212), "96": (94, 234, 212),
}
PROMPT = r"PS C:\> "

FONTS = [r"C:\Windows\Fonts\CascadiaMono.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", "/System/Library/Fonts/Menlo.ttc"]
FONT = ImageFont.truetype(next(p for p in FONTS if os.path.exists(p)), SIZE)
CELL = FONT.getlength("M")

Line = list  # of (text, color) runs


def parse(text: str) -> list[Line]:
    """Turn the program's own ANSI colors into colored runs."""
    lines, color, bold, dim = [], None, False, False
    for raw in text.replace("\r", "").rstrip("\n").split("\n"):
        runs: Line = []
        for part in re.split(r"(\x1b\[[\d;]*m)", raw):
            if part.startswith("\x1b["):
                for code in part[2:-1].split(";"):
                    if code in ("", "0"):
                        color, bold, dim = None, False, False
                    elif code == "1":
                        bold = True
                    elif code == "2":
                        dim = True
                    elif code == "22":
                        bold = dim = False
                    else:
                        color = ANSI.get(code, color)
            elif part:
                runs.append((part, color or (WHITE if bold else FAINT if dim else TEXT)))
        lines.append(runs)
    return lines


class Demo:
    def __init__(self) -> None:
        self.lines: list[Line] = []
        self.frames: list[tuple[Image.Image, int]] = []  # image, milliseconds

    def draw(self, cursor: bool = False) -> Image.Image:
        img = Image.new("RGB", (W, H), BG)
        d = ImageDraw.Draw(img)
        d.rectangle((0, 0, W, BAR), fill=TOP)
        for i, c in enumerate(("31", "33", "32")):
            d.ellipse((20 + i * 24, 14, 32 + i * 24, 26), fill=ANSI[c])
        title = "mr-ducksafe"
        d.text(((W - d.textlength(title, FONT)) / 2, BAR / 2), title, FAINT, FONT, anchor="lm")
        x = PAD
        for row, runs in enumerate(self.lines[-ROWS:]):
            x, y = PAD, BAR + 16 + row * LINE
            for text, color in runs:
                d.text((x, y), text, color, FONT)
                x += CELL * len(text)
        if cursor:
            y = BAR + 16 + (min(len(self.lines), ROWS) - 1) * LINE
            d.rectangle((x + 1, y + 2, x + CELL, y + LINE - 4), fill=YELLOW)
        return img

    def show(self, ms: int, cursor: bool = False) -> None:
        self.frames.append((self.draw(cursor), ms))

    def type(self, text: str, pause: int = 500) -> None:
        """Type onto the last line."""
        self.show(700, cursor=True)
        self.lines[-1] = self.lines[-1] + [("", YELLOW)]
        for i in range(1, len(text) + 1):
            self.lines[-1][-1] = (text[:i], YELLOW)
            self.show(60, cursor=True)
        self.show(pause, cursor=True)

    def command(self, text: str) -> None:
        self.lines.append([(PROMPT, ANSI["36"])])
        self.type(text)

    def output(self, lines: list[Line]) -> None:
        for runs in lines:
            line = "".join(t for t, _ in runs)
            answer = re.match(r"(.*)\x1f(.*)\x1f", line)
            if answer:
                self.lines.append([(answer[1], TEXT)])
                self.show(1800)
                self.type(answer[2], 700)
                continue
            self.lines.append(runs)
            working = line.endswith("...")
            done = line.startswith("✓")
            self.show(1100 if working else 380 if done else 50)

    def popup(self, card: Image.Image) -> None:
        """The card opens over the terminal, as it does on Windows."""
        base = Image.blend(self.draw(), Image.new("RGB", (W, H), (0, 0, 0)), 0.55)
        for step, ms in ((0.86, 40), (0.94, 40), (0.99, 40), (1.0, 5200)):
            w = int(980 * step)
            h = int(w * card.height / card.width)
            img = base.copy()
            img.paste(card.resize((w, h), Image.LANCZOS), ((W - w) // 2, (H - h) // 2 + 6))
            self.frames.append((img, ms))


def build(lang: str, src: Path) -> Demo:
    d = Demo()
    d.command("mr-ducksafe scan")
    d.output(parse((src / f"{lang}-scan.txt").read_text(encoding="utf-8")))
    d.show(4200)
    d.lines = []
    d.command("mr-ducksafe fix")
    d.output(parse((src / f"{lang}-fix.txt").read_text(encoding="utf-8")))
    d.show(1800)
    d.popup(Image.open(src / f"{lang}-card.png").convert("RGB"))
    return d


def save_gif(d: Demo, out: Path) -> None:
    # One palette for all frames keeps the file small and free of flicker.
    sample = Image.new("RGB", (W, H * 2))
    sample.paste(d.frames[len(d.frames) // 3][0], (0, 0))
    sample.paste(d.frames[-1][0], (0, H))
    palette = sample.quantize(128, method=Image.Quantize.MEDIANCUT)
    imgs = [f.quantize(palette=palette, dither=Image.Dither.NONE) for f, _ in d.frames]
    imgs[0].save(out, save_all=True, append_images=imgs[1:], duration=[ms for _, ms in d.frames], loop=0, optimize=False)


def save_mp4(d: Demo, out: Path) -> None:
    cmd = ["ffmpeg", "-y", "-loglevel", "error", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{W}x{H}", "-r", str(FPS), "-i", "-",
           "-c:v", "libx264", "-crf", "24", "-preset", "slow", "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(out)]
    p = subprocess.Popen(cmd, stdin=subprocess.PIPE)
    clock = shown = 0.0
    for img, ms in d.frames:
        clock += ms
        while shown < clock:
            p.stdin.write(img.tobytes())
            shown += 1000 / FPS
    p.stdin.close()
    if p.wait():
        sys.exit("ffmpeg failed")


def main() -> None:
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(["go", "test", "./internal/cmd", "-run", "TestDemoOutput", "-count=1"], cwd=ROOT, check=True, env={**os.environ, "DEMO_DIR": tmp})
        for lang, suffix in (("en", ""), ("tr", ".tr")):
            d = build(lang, Path(tmp))
            print(lang, len(d.frames), "frames,", sum(ms for _, ms in d.frames) / 1000, "s")
            if sys.argv[1:2] == ["preview"]:
                for i in (18, len(d.frames) // 3, len(d.frames) * 3 // 5, -5, -1):
                    d.frames[i][0].save(Path(sys.argv[2]) / f"{lang}{i}.png")
                continue
            save_gif(d, ROOT / "docs" / f"demo{suffix}.gif")
            save_mp4(d, ROOT / "docs" / "media" / f"demo{suffix}.mp4")
            d.frames[-1][0].save(ROOT / "docs" / "media" / f"demo{suffix}.png", optimize=True)


if __name__ == "__main__":
    main()
