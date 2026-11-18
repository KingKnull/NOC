# AETHER ATLAS local font inventory

All runtime font requests resolve to this packaged directory. No remote font
service or installed desktop font is required. `manifest.json` records source
package, weight/style, bytes, license and SHA-256 for every shipped WOFF2.

| Family | Files | Weights/styles | License |
| --- | --- | --- | --- |
| Inter | 7 | Variable 100–900, normal; Latin/extended, Greek/extended, Cyrillic/extended, Vietnamese | [inter-OFL.txt](inter-OFL.txt) |
| JetBrains Mono | 6 | Variable 100–800, normal; Latin/extended, Greek, Cyrillic/extended, Vietnamese | [jetbrains-mono-OFL.txt](jetbrains-mono-OFL.txt) |
| Cairo | 4 | Arabic subset, normal 400/500/600/700 | [cairo-OFL.txt](cairo-OFL.txt) |

The 17 files total 359,788 bytes. Unicode ranges load the needed script;
normal Latin Inter and JetBrains Mono are preloaded. `font-display: swap`
retains ordinary system fallbacks while decoding. Unused legacy IBM Plex and
italic files were removed under UI-UX-003; original license notices stay intact.

Cairo is the selected Arabic face. The console stays left-to-right; the user removed its RTL layout preference.
Arabic content still uses the bundled face. The new genuine 700 face comes from
`@fontsource/cairo@5.3.0`, matching existing Cairo assets and license. No font is
renamed or synthesized as IBM Plex Sans Arabic.

Verify from the repository root:

```sh
npm run lint:typography
npm run build
node scripts/check-console-assets.mjs --dist --require-arabic
python3 scripts/check-font-rendering.py
```

The Arabic gate checks that the selected face is bundled. Font/browser evidence
does not certify translation, screen-reader usability or physical wall distance.
