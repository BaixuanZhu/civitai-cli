# Research: icon design exploration (2026-12-19)

> **Superseded artwork.** The user rejected the blue-tile / white-ring mark
> below ("too ugly") after seeing it in the exe. Six new directions were
> rendered; the chosen one is **D1 dark glass**: tile `#1C2340` -> `#0B0F1F`
> with a 14% white hairline border, ring gradient `#5AD8FF` -> `#7A5CFF` ->
> `#FF5F8F` (stroke 26), white chevron (stroke 16; small frames use ring 28 /
> chevron 22, no border). The SVG blocks below are historical; the committed
> `assets/icon/*.svg` are the source of truth. Lessons: a saturated blue tile
> reads as a generic app button, and a heavy white ring dominates the mark --
> put the colour into the glyph and keep the tile dark and quiet.

Seven directions were drawn as SVG, rasterized with resvg, and inspected at
256/128/64/48/32/24/20/16px on light and dark backgrounds before the user
picked "C + prompt". Contact sheets lived in a scratch dir outside the repo.

## Candidates

| Id | Idea | Verdict |
|---|---|---|
| A1 / A2 | Blue tile, white `❯` + gradient block / bar cursor | Crisp at every size but the generic terminal icon (Windows Terminal, Hyper) -- rejected as unoriginal |
| B1 | C ring + thin chevron, narrow opening | Good at 256px; chevron smears into the ring below 32px |
| B2 | C ring + gradient block cursor | Clean at 16px but reads as "C + stop button"; prompt meaning lost |
| B3 | C ring with a 120-degree opening + thin rounded chevron | **Chosen** for 32px and up (reads "C❯", name + CLI) |
| B6 | C ring + solid chevron | Reads as a "next track" button at large sizes; **reused** for the small sizes where its boldness wins |
| C1 / C2 | Magnifier + gradient lens + check ("vet") | Legible but anonymous "search/security" look; bare variant vanishes on dark backgrounds |
| E1 | Bare `❯` + block, no tile | Light on dark backgrounds; looks undersized next to tiled app icons |

## Final artwork

Palette: tile `#2F8FFF` -> `#1257C8` (vertical gradient, top lighter);
chevron `#FFB65C` -> `#FF5F8F` -> `#B45CFF` (diagonal). The blue is in the
family of Civitai's site accent (Mantine blue) without copying its logo.

Geometry (viewBox 0 0 256 256; tile 16..240 with rx 52; glyph group shifted
+8 on x for optical centering; ring centre (112,128), r 58, opening 120
degrees on the right, round caps):

```svg
<!-- master: assets/icon/civ.svg (frames 32, 48, 64, 256) -->
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">
  <defs>
    <linearGradient id="tile" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#2F8FFF"/><stop offset="1" stop-color="#1257C8"/>
    </linearGradient>
    <linearGradient id="prompt" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0" stop-color="#FFB65C"/><stop offset="0.5" stop-color="#FF5F8F"/>
      <stop offset="1" stop-color="#B45CFF"/>
    </linearGradient>
  </defs>
  <rect x="16" y="16" width="224" height="224" rx="52" fill="url(#tile)"/>
  <g transform="translate(8 0)">
    <path d="M141 77.8A58 58 0 1 0 141 178.2" fill="none" stroke="#fff" stroke-width="30" stroke-linecap="round"/>
    <path d="M128 90 180 128 128 166" fill="none" stroke="url(#prompt)" stroke-width="18" stroke-linecap="round" stroke-linejoin="round"/>
  </g>
</svg>
```

```svg
<!-- small: assets/icon/civ-small.svg (frames 16, 20, 24) -->
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256" width="256" height="256">
  <!-- same defs + tile as above -->
  <g transform="translate(8 0)">
    <path d="M141 77.8A58 58 0 1 0 141 178.2" fill="none" stroke="#fff" stroke-width="30" stroke-linecap="round"/>
    <path d="M130 96 182 128 130 160 146 128Z" fill="url(#prompt)" stroke="url(#prompt)" stroke-width="10" stroke-linejoin="round"/>
  </g>
</svg>
```

## Frame table

| Size | Source artwork | Payload in exe |
|---|---|---|
| 16, 20, 24 | civ-small.svg | 32-bit DIB |
| 32, 48, 64 | civ.svg | 32-bit DIB |
| 256 | civ.svg | PNG verbatim |

Rationale: DIB for everything below 256 keeps older shell paths and third-
party tools happy; PNG for 256 keeps the size cost near zero.
