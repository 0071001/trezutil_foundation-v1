"""Draws the abstract header pictures (public/headers/*.svg): greys and the logo's green, nothing else.

The motif starts from the logo (three dots, the last one green). Each section gets a quiet variation that hints at its
subject. Shapes sit on the right and fade to nothing on the left, so the title is never on top of anything busy.
Strokes are mid grey with transparency, so one file serves the light and the dark theme.

Run: python scripts/header-art.py
"""
import math
import pathlib

GREY = '#8a8f98'
GREEN = '#2bb673'
W, H = 640, 160
# How present the pictures are: 1 is the first version, lower is quieter. One number for all of them.
STRENGTH = 0.5
OUT = pathlib.Path(__file__).resolve().parents[1] / 'public' / 'headers'


def circle(x, y, r, fill=None, stroke=GREY, width=1.2, opacity=0.35):
    if fill:
        return f'<circle cx="{x:g}" cy="{y:g}" r="{r:g}" fill="{fill}" opacity="{opacity:g}"/>'
    return f'<circle cx="{x:g}" cy="{y:g}" r="{r:g}" fill="none" stroke="{stroke}" stroke-width="{width:g}" opacity="{opacity:g}"/>'


def path(d, stroke=GREY, width=1.2, opacity=0.35, dash=None):
    extra = f' stroke-dasharray="{dash}"' if dash else ''
    return f'<path d="{d}" fill="none" stroke="{stroke}" stroke-width="{width:g}" stroke-linecap="round" opacity="{opacity:g}"{extra}/>'


def rect(x, y, w, h, r=8, fill=None, stroke=GREY, opacity=0.35):
    if fill:
        return f'<rect x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="{r:g}" fill="{fill}" opacity="{opacity:g}"/>'
    return f'<rect x="{x:g}" y="{y:g}" width="{w:g}" height="{h:g}" rx="{r:g}" fill="none" stroke="{stroke}" stroke-width="1.2" opacity="{opacity:g}"/>'


def logo_dots(x, y, r=9, gap=26):
    return [circle(x, y, r, fill=GREY, opacity=0.35), circle(x + gap, y, r, fill=GREY, opacity=0.55), circle(x + 2 * gap, y, r, fill=GREEN, opacity=0.9)]


def default():
    return [circle(520, 80, r, opacity=0.28 - i * 0.04) for i, r in enumerate((34, 58, 84, 112))] + logo_dots(468, 80)


def food():  # plates seen from above
    out = []
    for x, y, r in ((560, 82, 62), (452, 38, 36), (440, 128, 22)):
        out += [circle(x, y, r), circle(x, y, r * 0.68, opacity=0.22)]
    out += [path('M372 40 C 392 60, 392 100, 372 120', opacity=0.25), circle(560, 82, 12, fill=GREEN, opacity=0.85), circle(452, 38, 6, fill=GREY)]
    return out


def delivery():  # a route with its stops
    out = [path('M300 128 C 360 128, 360 52, 430 52 S 500 118, 560 108 S 610 54, 624 40', width=1.8, dash='2 9', opacity=0.55)]
    out += [path('M330 148 C 420 108, 470 150, 640 96', opacity=0.18), path('M360 16 C 450 58, 540 6, 640 44', opacity=0.18)]
    out += [circle(300, 128, 6, fill=GREY), circle(430, 52, 6, fill=GREY, opacity=0.55), circle(624, 40, 9, fill=GREEN, opacity=0.9), circle(624, 40, 20, stroke=GREEN, opacity=0.35)]
    return out


def orders():  # stacked parcels
    out = []
    for x, y, s in ((470, 74, 62), (540, 40, 52), (540, 100, 40), (410, 104, 34)):
        out += [rect(x, y, s, s, 10), path(f'M{x} {y + s * 0.36} H{x + s}', opacity=0.22)]
    out += [circle(596, 52, 7, fill=GREEN, opacity=0.9)]
    return out


def business():  # quiet bars and a rising line
    out = [rect(400 + i * 34, 130 - h, 20, h, 6, fill=GREY, opacity=0.13 + i * 0.02) for i, h in enumerate((34, 52, 44, 70, 62, 92, 108))]
    out += [path('M410 96 L 444 80 L 478 86 L 512 56 L 546 62 L 580 34 L 614 18', width=1.8, opacity=0.5), circle(614, 18, 7, fill=GREEN, opacity=0.9)]
    return out


def negotiation():  # two circles meeting
    return [circle(480, 80, 58), circle(552, 80, 58), circle(480, 80, 40, opacity=0.18), circle(552, 80, 40, opacity=0.18),
            circle(516, 80, 8, fill=GREEN, opacity=0.9), path('M360 80 H 410', opacity=0.3), path('M622 80 H 640', opacity=0.3)]


def suppliers():  # a network
    points = [(404, 46), (462, 108), (506, 40), (560, 92), (612, 34), (620, 136), (368, 118)]
    links = [(0, 1), (0, 2), (1, 3), (2, 3), (3, 4), (3, 5), (1, 6), (2, 4)]
    out = [path(f'M{points[a][0]} {points[a][1]} L{points[b][0]} {points[b][1]}', opacity=0.28) for a, b in links]
    out += [circle(x, y, 7, fill=GREEN if i == 3 else GREY, opacity=0.9 if i == 3 else 0.45) for i, (x, y) in enumerate(points)]
    return out


def automation():  # loops that turn by themselves
    out = []
    for r, start, sweep, opacity in ((64, -60, 280, 0.4), (46, 100, 260, 0.3), (84, 20, 200, 0.2)):
        cx, cy = 540, 80
        a, b = math.radians(start), math.radians(start + sweep)
        large = 1 if sweep > 180 else 0
        out.append(path(f'M{cx + r * math.cos(a):.1f} {cy + r * math.sin(a):.1f} A{r} {r} 0 {large} 1 {cx + r * math.cos(b):.1f} {cy + r * math.sin(b):.1f}', width=1.8, opacity=opacity))
    return out + [circle(540, 80, 12, fill=GREEN, opacity=0.9), circle(420, 80, 5, fill=GREY), circle(392, 80, 4, fill=GREY, opacity=0.25)]


def operations():  # steps along a line
    out = [path('M372 80 H 624', opacity=0.3)]
    for i, x in enumerate((388, 448, 508, 568, 624)):
        out += [circle(x, 80, 11), circle(x, 80, 4, fill=GREEN if i == 2 else GREY, opacity=0.9 if i == 2 else 0.45)]
    out += [path('M448 69 C 448 30, 508 30, 508 69', opacity=0.2), path('M508 91 C 508 130, 568 130, 568 91', opacity=0.2)]
    return out


def admin():  # a calm grid
    out = []
    for row in range(5):
        for col in range(11):
            x, y = 388 + col * 24, 32 + row * 24
            green = (row, col) == (2, 8)
            out.append(circle(x, y, 4.5 if green else 2.4, fill=GREEN if green else GREY, opacity=0.95 if green else 0.18 + col * 0.025))
    return out


SECTIONS = {'default': default, 'food': food, 'delivery': delivery, 'orders': orders, 'business': business, 'negotiation': negotiation,
            'suppliers': suppliers, 'automation': automation, 'operations': operations, 'admin': admin}


def svg(shapes):
    return (f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {W} {H}" width="{W}" height="{H}" preserveAspectRatio="xMaxYMid slice">'
            f'<defs><linearGradient id="f" x1="0" y1="0" x2="1" y2="0"><stop offset="0.35" stop-color="#fff" stop-opacity="0"/>'
            f'<stop offset="0.75" stop-color="#fff" stop-opacity="1"/></linearGradient>'
            f'<mask id="m" maskUnits="userSpaceOnUse" x="0" y="0" width="{W}" height="{H}"><rect width="{W}" height="{H}" fill="url(#f)"/></mask></defs>'
            f'<g mask="url(#m)" opacity="{STRENGTH:g}">{"".join(shapes)}</g></svg>\n')


if __name__ == '__main__':
    OUT.mkdir(parents=True, exist_ok=True)
    for name, draw in SECTIONS.items():
        (OUT / f'{name}.svg').write_text(svg(draw()), encoding='utf-8', newline='\n')
    print(len(SECTIONS), 'headers written to', OUT)
