# Brand assets

`icon.svg` is the master. Everything else here is rendered from it.

## Palette

| Role | Hex |
|---|---|
| Ink (bird, wordmark) | `#0D0D0D` |
| Gold (beak, eye patch) | `#F5B700` |
| Paper (tile, backgrounds) | `#F4F1EA` |
| Muted (caption text) | `#6B665C` |

## Files

| File | Use |
|---|---|
| `icon.svg` | Master. Rounded tile baked in. Source of truth |
| `icon-1024.png` … `icon-64.png` | Same mark, rasterised. Docs, listings, anywhere a PNG is required |
| `icon-square.svg`, `icon-square-1024.png`, `icon-square-512.png` | Full bleed, no rounded corners. Use where the platform applies its own mask (GitHub avatars, iOS, macOS) |
| `icon-small.svg`, `icon-small-48/32/16.png` | Head crop of the master, scaled up so the eye and beak survive 16–48px. Favicons and tray-sized slots |
| `icon-mono.svg`, `icon-mono-512.png` | One colour via `currentColor`, eye punched out. Terminal, single-colour print, stamps |
| `lockup.svg`, `lockup-dark.svg`, `lockup.png` | Icon + wordmark, for light and dark backgrounds (and a 640px PNG). Wordmark is outlined Inter Bold, so it renders identically everywhere |
| `social-preview.svg`, `social-preview.png` | 1280×640 card for the repo's social preview |

## Rules

- **Minimum sizes:** 48px for the master, 16px for the small mark. Below 48px the wing and the gap between the mandibles stop resolving — switch to `icon-small`.
- **Clear space:** keep at least a quarter of the tile's width free on every side. In the lockup, the gap between tile and wordmark is the minimum.
- **Don't** recolour, outline, rotate, squash, or apply an extra rounded mask to the tile. The corner radius is part of the mark.
- **On dark backgrounds** use `lockup-dark.svg`; the tile stays paper so the bird keeps its contrast.

## Rendering

PNGs are rendered from the SVGs at their native aspect ratio. The lockups and the social card use [Inter](https://rsms.me/inter/) Bold (SIL Open Font License) with the text converted to paths. If you redraw or resize anything, start from `icon.svg` and keep the ratios above.
