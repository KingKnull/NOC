# AETHER ATLAS local font inventory

All application font requests resolve to this packaged directory. No font CDN,
remote CSS import, Fontsource package, or installed desktop font is required at
runtime. Files are copied unchanged from existing local Fontsource packages;
no package dependencies were added. `manifest.json` records each new file,
source package version, weight/style, byte length, license and SHA-256 digest.

| Family | Files | Weights/styles | License |
| --- | --- | --- | --- |
| Inter | 14 WOFF2 | Variable 100–900; normal and italic; Latin, Latin extended, Greek, Greek extended, Cyrillic, Cyrillic extended, Vietnamese | [inter-OFL.txt](inter-OFL.txt) |
| JetBrains Mono | 12 WOFF2 | Variable 100–800; normal and italic; Latin, Latin extended, Greek, Cyrillic, Cyrillic extended, Vietnamese | [jetbrains-mono-OFL.txt](jetbrains-mono-OFL.txt) |
| Cairo Arabic fallback | 3 WOFF2 | Static 400, 500, 600; Arabic subset | [cairo-OFL.txt](cairo-OFL.txt) |
| Original IBM Plex Sans / IBM Plex Mono | 5 retained WOFF2 | Sans 400/500/600; Mono 400/500; no longer referenced by application CSS | [OFL.txt](OFL.txt) |

The 29 newly used files total 672,724 bytes. Unicode ranges select the necessary
script subset; the browser does not load the complete inventory for each page.
The normal Latin Inter face is preloaded. Other subsets and monospace/Arabic
faces load on demand. Fonts use `font-display: swap` and ordinary system
fallbacks while decoding.

Upstream projects: [Inter](https://github.com/rsms/inter),
[JetBrains Mono](https://github.com/JetBrains/JetBrainsMono),
[Cairo](https://github.com/Gue3bara/Cairo). Their preserved license files include
copyright notices and the complete SIL Open Font License 1.1. The original IBM
notice is retained and now includes the full license text.

**IBM Plex Sans Arabic is not bundled.** It was absent locally, external DNS
resolution failed, and the user confirmed no existing package was available.
The stack names it first for Arabic and uses the explicitly named local Cairo
fallback. Cairo is not renamed or represented as IBM Plex Sans Arabic.

To close this requirement, obtain genuine IBM Plex Sans Arabic files and their
license from [IBM Plex](https://github.com/IBM/plex), add local font-face rules
covering 400/500/600, update the manifest and preserve the supplied copyright
notice. Update `arabicPrimary.status` to `bundled` only after those files are
present and verified. Run:

```sh
npm run lint:typography
npm run build
node scripts/check-console-assets.mjs --dist --require-arabic
python3 scripts/check-font-rendering.py
npm run test:ui
```

The strict `--require-arabic` gate intentionally fails until the actual required
family is bundled. Ordinary local-asset checks explicitly report this gap.
