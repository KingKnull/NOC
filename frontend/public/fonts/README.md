# AETHER ATLAS local font inventory

All runtime font requests resolve to this packaged directory. No font CDN,
remote CSS import, runtime Fontsource package, or installed desktop font is
required. `manifest.json` records the source package, weight/style, byte
length, license, and SHA-256 digest for every shipped WOFF2 binary.

| Family | Files | Weights/styles | License |
| --- | --- | --- | --- |
| Inter | 7 | Variable 100–900 normal; Latin/extended, Greek/extended, Cyrillic/extended, Vietnamese | [inter-OFL.txt](inter-OFL.txt) |
| JetBrains Mono | 6 | Variable 100–800 normal; Latin/extended, Greek, Cyrillic/extended, Vietnamese | [jetbrains-mono-OFL.txt](jetbrains-mono-OFL.txt) |
| IBM Plex Sans Arabic | 4 | Static 400/500/600/700 normal; Arabic subset (primary Arabic UI face) | [ibm-plex-sans-arabic-OFL.txt](ibm-plex-sans-arabic-OFL.txt) |
| Cairo | 4 | Static 400/500/600/700 normal; Arabic subset (secondary offline fallback) | [cairo-OFL.txt](cairo-OFL.txt) |

The 21 bundled WOFF2 files total 537,900 bytes (down from 969,192 bytes prior
to removing unused italic and legacy non-variable IBM Plex Sans/Mono files).
Unicode ranges select only the needed script subset; normal Latin `Inter` and
`JetBrains Mono` variable files are preloaded in `frontend/index.html` and
paired with metric-matched local fallback faces (`Inter Fallback`,
`JetBrains Mono Fallback`) using `font-display: swap`.

`IBM Plex Sans Arabic` (`@fontsource/ibm-plex-sans-arabic@5.3.0`) is bundled as
the primary Arabic face, with `Cairo` (`@fontsource/cairo@5.3.0`) retained as
an offline fallback. The English console runs left-to-right; Arabic content
(`lang="ar"`) selects the bundled Arabic stack automatically. All preserved
license files include upstream copyright notices and the full SIL Open Font
License 1.1 ([OFL.txt](OFL.txt) is also retained).

Verify from the repository root:

```sh
npm run lint:typography
npm run check:ui-colors
npm run build
node scripts/check-console-assets.mjs --dist --require-arabic
python3 scripts/check-font-rendering.py
```

The Arabic asset gate checks that the primary Arabic face is bundled and
verified by digest. Font and browser checks do not certify translation,
screen-reader usability, or physical wallboard viewing distance.
