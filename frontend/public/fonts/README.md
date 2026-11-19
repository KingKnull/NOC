# AETHER ATLAS local font inventory

All application font requests resolve to this packaged directory. No font CDN,
remote CSS import, runtime Fontsource package, or installed desktop font is
required. `manifest.json` records every bundled file, source package version,
weight/style, byte length, license and SHA-256 digest.

| Family | Files | Weights/styles | License |
| --- | --- | --- | --- |
| Inter | 7 WOFF2 | Variable 100–900 normal; Latin, Latin extended, Greek, Greek extended, Cyrillic, Cyrillic extended, Vietnamese | [inter-OFL.txt](inter-OFL.txt) |
| JetBrains Mono | 6 WOFF2 | Variable 100–800 normal; Latin, Latin extended, Greek, Cyrillic, Cyrillic extended, Vietnamese | [jetbrains-mono-OFL.txt](jetbrains-mono-OFL.txt) |
| IBM Plex Sans Arabic | 4 WOFF2 | Static 400, 500, 600, 700 normal; Arabic subset (primary Arabic UI family) | [ibm-plex-sans-arabic-OFL.txt](ibm-plex-sans-arabic-OFL.txt) |
| Cairo Arabic fallback | 3 WOFF2 | Static 400, 500, 600 normal; Arabic subset (secondary offline fallback) | [cairo-OFL.txt](cairo-OFL.txt) |

The 20 bundled WOFF2 files total 523,948 bytes (unused italic and superseded
non-variable IBM Plex Sans/Mono binaries were removed). Unicode ranges select
only the required script subset; browsers do not load the complete inventory on
any page. Both the Latin `Inter` and Latin `JetBrains Mono` variable faces are
preloaded in `frontend/index.html`, paired with metric-matched local fallback
`@font-face` rules (`Inter Fallback`, `JetBrains Mono Fallback`) and
`font-display: swap` to avoid layout shift while decoding.

Upstream projects: [Inter](https://github.com/rsms/inter),
[JetBrains Mono](https://github.com/JetBrains/JetBrainsMono),
[IBM Plex](https://github.com/IBM/plex), and
[Cairo](https://github.com/Gue3bara/Cairo). All preserved license files include
upstream copyright notices and the complete SIL Open Font License 1.1
([OFL.txt](OFL.txt) is also retained).

Verification commands:

```sh
npm run lint:typography
npm run build
node scripts/check-console-assets.mjs --dist --require-arabic
python3 scripts/check-font-rendering.py
npm run test:ui
```
