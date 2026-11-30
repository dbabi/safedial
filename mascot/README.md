# Pin, the safedial mascot

<p align="center">
<img src="safedial-mascot.png" alt="Pin, the safedial mascot: a teal rotary dial with a gold push-pin through its top" width="128">
</p>

Pin is a rotary dial with a gold push-pin through the top.
safedial pins each connection to the address it checked, and Pin is that pin.
The finger holes go all the way round, except at the top, where the pin goes in.
Pin is a cousin of Snib, the [agentbox](https://github.com/dbabi/agentbox) mascot, and shares Snib's palette.

## Palette

| Key | Hex | Name | Use |
|---|---|---|---|
| `o` | `#2a1f45` | Ink | Outline, eyes, smile, finger holes, the wordmark's shadow |
| `h` | `#f6f2ff` | Highlight | Glints, catchlights, background of the banner and the social preview |
| `t` | `#cfc3ff` | Light | The shadow under the feet, the social preview's frame |
| `b` | `#7cf5d0` | Mint | The lit top-left of the dial |
| `B` | `#3fc9a8` | Teal | The dial |
| `D` | `#238f80` | Deep teal | The shaded bottom-right of the dial, the feet |
| `f` | `#a48df5` | Purple | The lit rim of each finger hole, the wordmark |
| `s` | `#7259d1` | Shade purple | The tagline |
| `d` | `#5a43b0` | Deep purple | The pin's needle |
| `p` | `#ff8fb8` | Blush | Cheeks |
| `g` | `#ffcc4d` | Gold | The pin's head |
| `G` | `#e0902f` | Gold shade | The pin head's shaded side |

Light comes from the top-left. The outline is Ink, not black.

## Files

| File | Grid | Size |
|---|---|---|
| `safedial-mascot.png` | 32 × 32 | 512 × 512 (16x) |
| `icon-256.png` | 32 × 32 | 256 × 256 (8x) |
| `icon-32.png` | 32 × 32 | 32 × 32 |
| `banner.png` | 160 × 40 | 1280 × 320 (8x); show it 640 px wide |
| `social-preview.png` | 160 × 80 | 1280 × 640 (8x), for the repository's social preview |
| `pin.txt` | 32 × 32 | the mascot's grid as text, one palette key per pixel |

Show each file at a whole-number multiple of its grid, so every art pixel stays square.
In a GitHub README, set `width` to the PNG width divided by a whole number.

## Edit

Every file is drawn by `hack/mascot.py`, with no image libraries:

```sh
python3 -I hack/mascot.py
```

It writes the same bytes on every run. `TestMascotReproducible` in `hack/` fails if a committed file differs from what the script draws.
