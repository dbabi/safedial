#!/usr/bin/env python3
"""Draw Pin, the safedial mascot, and write its PNGs into mascot/.

Pin is a rotary dial with a push-pin through its top: safedial pins each connection to the address it checked.
Everything is drawn on small pixel grids and scaled by whole numbers, so the output is byte-identical on every run.
The palette is agentbox's (Snib's), with teal for the body, so the two read as a family.
Usage: python3 -I hack/mascot.py [out dir]   (default: mascot/ next to hack/)
"""
import math, os, struct, sys, zlib

PAL = {
    'o': (0x2a, 0x1f, 0x45),  # Ink: outlines, eyes, holes
    'h': (0xf6, 0xf2, 0xff),  # Highlight: glints, banner background
    't': (0xcf, 0xc3, 0xff),  # Light: wordmark shadow, foot shadow
    'b': (0x7c, 0xf5, 0xd0),  # Mint: lit body
    'B': (0x3f, 0xc9, 0xa8),  # Teal: body
    'D': (0x23, 0x8f, 0x80),  # Deep teal: body shade
    'f': (0xa4, 0x8d, 0xf5),  # Body purple: wordmark fill, finger-hole rims
    's': (0x72, 0x59, 0xd1),  # Shade purple: tagline
    'p': (0xff, 0x8f, 0xb8),  # Blush: cheeks
    'g': (0xff, 0xcc, 0x4d),  # Gold: pin head
    'G': (0xe0, 0x90, 0x2f),  # Gold shade
    'd': (0x5a, 0x43, 0xb0),  # Deep purple: pin needle
}


def grid(w, h, fill='.'):
    return [[fill] * w for _ in range(h)]


def put(g, x, y, c):
    if 0 <= y < len(g) and 0 <= x < len(g[0]):
        g[y][x] = c


def pin(size=32):
    """The 32 x 32 mascot."""
    g = grid(size, size)
    cx, cy, r = 15.5, 18.0, 11.2
    # body: a disc, lit from the top-left
    for y in range(size):
        for x in range(size):
            dx, dy = x - cx, y - cy
            d = math.hypot(dx, dy)
            if d <= r:
                g[y][x] = 'D' if dx + dy > 7 else ('b' if dx + dy < -8 else 'B')
    # outline: every empty pixel next to the body
    body = {(x, y) for y in range(size) for x in range(size) if g[y][x] != '.'}
    for x, y in body:
        for nx, ny in ((x + 1, y), (x - 1, y), (x, y + 1), (x, y - 1)):
            if (nx, ny) not in body:
                put(g, nx, ny, 'o')
    # finger holes: eight round-ish holes around the dial, the top one left open for the pin
    for i in range(8):
        a = math.radians(-90 + 45 * i)
        hx, hy = round(cx + 7.6 * math.cos(a) - 0.5), round(cy + 7.6 * math.sin(a) - 0.5)
        if i == 0:
            continue
        for x, y in ((hx, hy), (hx + 1, hy), (hx, hy + 1), (hx + 1, hy + 1)):
            put(g, x, y, 'o')
        put(g, hx, hy, 'f')  # a lit rim on the top-left of each hole
    # face in the centre: two eyes with catchlights, cheeks and a small smile
    for ex in (12, 18):
        for x, y in ((ex, 16), (ex + 1, 16), (ex, 17), (ex + 1, 17)):
            put(g, x, y, 'o')
        put(g, ex, 16, 'h')
    put(g, 11, 19, 'p'); put(g, 20, 19, 'p')
    for x in (14, 15, 16, 17):
        put(g, x, 20, 'o')
    put(g, 13, 19, 'o'); put(g, 18, 19, 'o')
    # glint on the lit edge
    put(g, 9, 11, 'h'); put(g, 10, 10, 'h'); put(g, 8, 13, 'h')
    # the push-pin: gold head above the dial, needle into the top hole
    for x, y in ((14, 2), (15, 2), (16, 2), (13, 3), (14, 3), (15, 3), (16, 3), (17, 3), (13, 4), (14, 4), (15, 4), (16, 4), (17, 4), (14, 5), (15, 5), (16, 5)):
        put(g, x, y, 'g')
    for x, y in ((17, 3), (17, 4), (16, 5), (15, 5)):
        put(g, x, y, 'G')
    put(g, 14, 3, 'h')
    for x, y in ((13, 1), (14, 1), (15, 1), (16, 1), (12, 2), (17, 2), (12, 3), (18, 3), (12, 4), (18, 4), (13, 5), (17, 5), (14, 6), (16, 6)):
        put(g, x, y, 'o')
    for y in (6, 7, 8, 9):
        put(g, 15, y, 'd')
    # feet
    for fx in (9, 19):
        for x in range(fx, fx + 4):
            put(g, x, 29, 'o')
            put(g, x, 30, 'o')
        put(g, fx + 1, 29, 'D'); put(g, fx + 2, 29, 'D')
        put(g, fx, 31, '.')
    for x in range(8, 24):
        if g[31][x] == '.':
            g[31][x] = 't'  # shadow under the feet
    return g


FONT5x7 = {  # the wordmark, lower case
    's': [".....", ".....", ".####", "#....", ".###.", "....#", "####."],
    'a': [".....", ".....", ".###.", "....#", ".####", "#...#", ".####"],
    'f': ["..##.", ".#...", "####.", ".#...", ".#...", ".#...", ".#..."],
    'e': [".....", ".....", ".###.", "#...#", "#####", "#....", ".###."],
    'd': ["....#", "....#", ".####", "#...#", "#...#", "#...#", ".####"],
    'i': ["..#..", ".....", ".##..", "..#..", "..#..", "..#..", ".###."],
    'l': [".##..", "..#..", "..#..", "..#..", "..#..", "..#..", ".###."],
}
FONT3x5 = {  # the tagline, upper case
    'A': [".#.", "#.#", "###", "#.#", "#.#"], 'C': [".##", "#..", "#..", "#..", ".##"],
    'D': ["##.", "#.#", "#.#", "#.#", "##."], 'E': ["###", "#..", "##.", "#..", "###"],
    'G': [".##", "#..", "#.#", "#.#", ".##"], 'H': ["#.#", "#.#", "###", "#.#", "#.#"],
    'I': ["###", ".#.", ".#.", ".#.", "###"], 'K': ["#.#", "#.#", "##.", "#.#", "#.#"],
    'L': ["#..", "#..", "#..", "#..", "###"], 'N': ["##.", "#.#", "#.#", "#.#", "#.#"],
    'O': [".#.", "#.#", "#.#", "#.#", ".#."], 'R': ["##.", "#.#", "##.", "#.#", "#.#"],
    'S': [".##", "#..", ".#.", "..#", "##."], 'V': ["#.#", "#.#", "#.#", "#.#", ".#."],
    'W': ["#.#", "#.#", "###", "###", "#.#"], 'T': ["###", ".#.", ".#.", ".#.", ".#."],
    'P': ["##.", "#.#", "##.", "#..", "#.."], 'Y': ["#.#", "#.#", ".#.", ".#.", ".#."], ',': ["...", "...", "...", ".#.", "#.."],
    '.': ["...", "...", "...", "...", ".#."], ' ': ["...", "...", "...", "...", "..."],
}


def text(g, s, x, y, font, w, c, scale=1, outline=None, shadow=None):
    pts = set()
    for ch in s:
        for j, row in enumerate(font[ch]):
            for i, v in enumerate(row):
                if v == '#':
                    for sy in range(scale):
                        for sx in range(scale):
                            pts.add((x + i * scale + sx, y + j * scale + sy))
        x += (w + 1) * scale
    if shadow:
        for px, py in pts:
            put(g, px + 1, py + 1, shadow)
    if outline:
        # outline only the outside: holes inside a letter keep the background, so the letters stay open
        xs, ys = [p[0] for p in pts], [p[1] for p in pts]
        x0, x1, y0, y1 = min(xs) - 1, max(xs) + 1, min(ys) - 1, max(ys) + 1
        outside, todo = set(), [(x0, y0)]
        while todo:
            q = todo.pop()
            if q in outside or q in pts or not (x0 <= q[0] <= x1 and y0 <= q[1] <= y1):
                continue
            outside.add(q)
            todo += [(q[0] + 1, q[1]), (q[0] - 1, q[1]), (q[0], q[1] + 1), (q[0], q[1] - 1)]
        for px, py in pts:
            for n in ((px + 1, py), (px - 1, py), (px, py + 1), (px, py - 1)):
                if n in outside:
                    put(g, n[0], n[1], outline)
    for px, py in pts:
        put(g, px, py, c)
    return x


def width(s, w, scale=1):
    return len(s) * (w + 1) * scale - scale


def paste(dst, src, ox, oy, scale=1):
    for y, row in enumerate(src):
        for x, c in enumerate(row):
            if c != '.':
                for sy in range(scale):
                    for sx in range(scale):
                        put(dst, ox + x * scale + sx, oy + y * scale + sy, c)


def banner(w=160, h=40):
    g = grid(w, h, 'h')
    paste(g, pin(), 6, 4)
    word, tag = "safedial", "PINNED, CHECKED DIALING"
    x0 = 46
    text(g, word, x0, 5, FONT5x7, 5, 'f', scale=2, shadow='o')
    text(g, tag, x0 + 1, 27, FONT3x5, 3, 's')
    return g


def social(w=160, h=80):
    g = grid(w, h, 'h')
    for x in range(w):
        g[0][x] = g[h - 1][x] = 't'
    for y in range(h):
        g[y][0] = g[y][w - 1] = 't'
    word = "safedial"
    text(g, word, (w - width(word, 5, 2)) // 2, 7, FONT5x7, 5, 'f', scale=2, shadow='o')
    paste(g, pin(), 22, 33)
    lines = ["RESOLVE ONCE.", "CHECK EVERY ANSWER.", "DIAL WHAT PASSED."]
    for n, line in enumerate(lines):
        text(g, line, 66, 40 + 9 * n, FONT3x5, 3, 's' if n < 2 else 'o')
    return g


def png(g, scale, path, bg_transparent=True):
    h, w = len(g) * scale, len(g[0]) * scale
    raw = bytearray()
    for row in g:
        line = bytearray([0])
        for c in row:
            px = (0, 0, 0, 0) if c == '.' and bg_transparent else PAL[c if c != '.' else 'h'] + (255,)
            line += bytes(px) * scale
        raw += bytes(line) * scale
    def chunk(t, d):
        return struct.pack('>I', len(d)) + t + d + struct.pack('>I', zlib.crc32(t + d) & 0xffffffff)
    data = b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', w, h, 8, 6, 0, 0, 0))
    data += chunk(b'IDAT', zlib.compress(bytes(raw), 9)) + chunk(b'IEND', b'')
    with open(path, 'wb') as f:
        f.write(data)


def main(out):
    os.makedirs(out, exist_ok=True)
    p = pin()
    png(p, 16, os.path.join(out, 'safedial-mascot.png'))  # 512 x 512
    png(p, 1, os.path.join(out, 'icon-32.png'))
    png(p, 8, os.path.join(out, 'icon-256.png'))
    png(banner(), 8, os.path.join(out, 'banner.png'))  # 1280 x 320
    png(social(), 8, os.path.join(out, 'social-preview.png'))  # 1280 x 640
    with open(os.path.join(out, 'pin.txt'), 'w') as f:  # the grid, for review in a diff
        f.write('\n'.join(''.join(r) for r in p) + '\n')


if __name__ == '__main__':
    main(sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'mascot'))
