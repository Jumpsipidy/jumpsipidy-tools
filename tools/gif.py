#!/usr/bin/env python3
"""Render ANSI frames from record_test.go into GIFs that look like a terminal window.
usage: python3 tools/gif.py <frames dir> <out dir>"""
import glob, os, re, subprocess, sys
from PIL import Image, ImageDraw, ImageFont

FONTS = [os.path.expanduser("~/.local/share/fonts/NerdFonts/JetBrainsMonoNerdFontMono-Regular.ttf"),
         "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"]
BOLD = [os.path.expanduser("~/.local/share/fonts/NerdFonts/JetBrainsMonoNerdFontMono-Bold.ttf"),
        "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"]
SIZE, BG, FG = 15, (13, 15, 23), (229, 231, 235)
font = [ImageFont.truetype(f, SIZE) for f in FONTS]
bold = [ImageFont.truetype(f, SIZE) for f in BOLD]
CW = round(font[0].getlength("M")); CH = round(SIZE * 1.32)
_cover = {}

def pick(ch, b):
    if ch not in _cover:
        _cover[ch] = 0
        for i, f in enumerate(FONTS):
            out = subprocess.run(["fc-query", "-f", "%{charset}", f], capture_output=True, text=True).stdout if f not in _cs else None
            if f not in _cs: _cs[f] = parse_cs(out)
            if any(a <= ord(ch) <= z for a, z in _cs[f]):
                _cover[ch] = i; break
    return (bold if b else font)[_cover[ch]]
_cs = {}
def parse_cs(s):
    r = []
    for part in s.split():
        a, _, z = part.partition("-")
        r.append((int(a, 16), int(z or a, 16)))
    return r

SGR = re.compile(r"\x1b\[([0-9;]*)m")
def cells(text):
    rows = []
    for line in text.split("\n"):
        row, fg, bg, b, dim, pos = [], FG, None, False, False, 0
        for m in SGR.finditer(line + "\x1b[m"):
            for ch in line[pos:m.start()]:
                c = fg
                if dim: c = tuple(int(v * 0.55 + BG[i] * 0.45) for i, v in enumerate(c))
                row.append((ch, c, bg, b))
            pos = m.end()
            p = [int(x) for x in m.group(1).split(";") if x] or [0]
            i = 0
            while i < len(p):
                v = p[i]
                if v == 0: fg, bg, b, dim = FG, None, False, False
                elif v == 1: b = True
                elif v == 2: dim = True
                elif v == 22: b = dim = False
                elif v == 39: fg = FG
                elif v == 49: bg = None
                elif v in (38, 48) and p[i + 1] == 2:
                    col = tuple(p[i + 2:i + 5]); i += 4
                    if v == 38: fg = col
                    else: bg = col
                i += 1
        rows.append(row)
    return rows

def render(text, cols, nrows):
    pad, bar = 18, 34
    W, H = cols * CW + pad * 2, nrows * CH + pad * 2 + bar
    img = Image.new("RGB", (W + 40, H + 40), (0, 0, 0, 0))
    img.paste((24, 24, 32), (0, 0, W + 40, H + 40))
    d = ImageDraw.Draw(img)
    d.rounded_rectangle((20, 20, 20 + W, 20 + H), 14, fill=BG, outline=(55, 60, 80))
    for i, c in enumerate([(255, 95, 87), (254, 188, 46), (40, 200, 64)]):
        d.ellipse((38 + i * 22, 31, 50 + i * 22, 43), fill=c)
    d.text((20 + W / 2, 37), "jumpsipidy tools", fill=(140, 145, 160), font=font[0], anchor="mm")
    oy, ox = 20 + bar + pad, 20 + pad
    for y, row in enumerate(cells(text)[:nrows]):
        for x, (ch, fg, bg, b) in enumerate(row[:cols]):
            X, Y = ox + x * CW, oy + y * CH
            if bg: d.rectangle((X, Y, X + CW, Y + CH), fill=bg)
            if ch != " ":
                d.text((X, Y + CH // 2), ch, fill=fg, font=pick(ch, b), anchor="lm")
    return img

def main(src, out):
    os.makedirs(out, exist_ok=True)
    scenes = sorted({os.path.basename(f).rsplit("_", 1)[0] for f in glob.glob(src + "/*.ans")})
    for s in scenes:
        files = sorted(glob.glob(f"{src}/{s}_*.ans"))
        frames = [render(open(f, encoding="utf8").read(), 110, 32) for f in files]
        frames = [f.resize((f.width * 3 // 4, f.height * 3 // 4), Image.LANCZOS) for f in frames]
        pal = [f.quantize(colors=128, method=Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE) for f in frames]
        durs = [66] * (len(pal) - 1) + [2500]
        pal[0].save(f"{out}/{s}.gif", save_all=True, append_images=pal[1:], duration=durs, loop=0, optimize=True, disposal=1)
        frames[-1].save(f"{out}/{s}.png")
        print(s, len(frames), "frames", os.path.getsize(f"{out}/{s}.gif") // 1024, "KB")

if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2])
