"""Offline native font/shaping checks; does not qualify browser CSS or layout.
Requires existing host FreeType, Fontconfig and pango-view; no Python packages.
WOFF2 is unpacked by FreeType into temporary SFNTs for the native renderer.
"""
import ctypes as c
import hashlib
import json
import os
from pathlib import Path
import subprocess
import tempfile
from xml.sax.saxutils import escape

ROOT = Path(__file__).resolve().parent.parent
OUTPUT = ROOT / 'artifacts/verification/typography'
OUTPUT.mkdir(parents=True, exist_ok=True)
manifest = json.loads((ROOT / 'frontend/public/fonts/manifest.json').read_text())
ft = c.CDLL('libfreetype.so.6')
ft.FT_Init_FreeType.argtypes = [c.POINTER(c.c_void_p)]
ft.FT_New_Face.argtypes = [c.c_void_p, c.c_char_p, c.c_long, c.POINTER(c.c_void_p)]
ft.FT_Load_Sfnt_Table.argtypes = [c.c_void_p, c.c_ulong, c.c_long, c.c_void_p, c.POINTER(c.c_ulong)]
ft.FT_Done_Face.argtypes = [c.c_void_p]
ft.FT_Done_FreeType.argtypes = [c.c_void_p]
library = c.c_void_p()
assert ft.FT_Init_FreeType(c.byref(library)) == 0
results = []
try:
    with tempfile.TemporaryDirectory(prefix='aether-native-fonts-') as temporary:
        folder = Path(temporary)
        font_dir = folder / 'fonts'
        font_dir.mkdir()
        font_checksums = set()
        for asset in manifest['assets']:
            source = ROOT / 'frontend/public/fonts' / asset['file']
            face = c.c_void_p()
            assert ft.FT_New_Face(library, os.fsencode(source), 0, c.byref(face)) == 0, source
            try:
                length = c.c_ulong()
                assert ft.FT_Load_Sfnt_Table(face, 0, 0, None, c.byref(length)) == 0
                data = c.create_string_buffer(length.value)
                assert ft.FT_Load_Sfnt_Table(face, 0, 0, data, c.byref(length)) == 0
                (font_dir / source.with_suffix('.ttf').name).write_bytes(data.raw)
                font_checksums.add(hashlib.sha256(data.raw).hexdigest())
            finally:
                ft.FT_Done_Face(face)
        config = folder / 'fonts.conf'
        config.write_text(f'<?xml version="1.0"?><!DOCTYPE fontconfig SYSTEM "urn:fontconfig:fonts.dtd">'
                          f'<fontconfig><include ignore_missing="yes">/etc/fonts/fonts.conf</include>'
                          f'<dir>{escape(str(font_dir))}</dir><cachedir>{escape(str(folder / "cache"))}</cachedir></fontconfig>')
        env = dict(os.environ, FONTCONFIG_FILE=str(config))
        arabic = 'مراقبة البنية التحتية\nحالة الشبكة: خطأ حرج\nوقت الاستجابة: ٢٠٠١'
        cases = [
            ('inter-body', 'Inter 14', 'Operator body text / CPU / SLA 99.95%', 'Inter', False),
            ('inter-heading', 'Inter Semi-Bold 30', 'Infrastructure inventory', 'Inter', False),
            ('mono-technical', 'JetBrains Mono 13', '2001:db8:85a3::8a2e:370:7334\n2026-11-12T20:51:03Z\nsha256:abcdef0123456789 != -> <=', 'JetBrains Mono', False),
            ('arabic-regular', 'IBM Plex Sans Arabic,Cairo,Inter 14', arabic, 'IBM Plex Sans Arabic', True),
            ('arabic-medium', 'IBM Plex Sans Arabic,Cairo,Inter Medium 14', arabic, 'IBM Plex Sans Arabic', True),
            ('arabic-semibold', 'IBM Plex Sans Arabic,Cairo,Inter Semi-Bold 14', arabic, 'IBM Plex Sans Arabic', True),
            ('arabic-bold', 'IBM Plex Sans Arabic,Cairo,Inter Bold 14', arabic, 'IBM Plex Sans Arabic', True),
            ('arabic-mixed', 'IBM Plex Sans Arabic,Cairo,Inter 14', 'عنوان الجهاز: \u2066<span font_desc="JetBrains Mono 13">2001:db8::1</span>\u2069\n'
             'وقت الرصد: \u2066<span font_desc="JetBrains Mono 13">2026-11-12T20:51:03Z</span>\u2069', 'IBM Plex Sans Arabic', True),
        ]
        for name, font, text, family, rtl in cases:
            serialized = OUTPUT / f'native-{name}.json'
            args = ['pango-view', '--no-display', '--pixels', f'--font={font}', f'--text={text}',
                    '--margin=16', '--background=#0b1015', '--foreground=#e4ebef',
                    f'--line-spacing={1.8 if rtl else 1.5}',
                    f'--output={OUTPUT / ("native-" + name + ".png")}', f'--serialize-to={serialized}']
            if rtl:
                args += ['--language=ar', '--rtl']
            if name == 'arabic-mixed':
                args += ['--markup']
            subprocess.run(args, env=env, check=True, capture_output=True, timeout=30)
            layout = json.loads(serialized.read_text())['output']
            assert layout['unknown-glyphs'] == 0, (name, 'missing glyphs', layout['unknown-glyphs'])
            runs = [run for line in layout['lines'] for run in line['runs'] if run.get('font')]
            assert any(run['font']['description'].startswith(family) for run in runs), (name, 'wrong family')
            assert all(run['font']['checksum'] in font_checksums for run in runs), (name, 'system font substitution')
            if rtl:
                assert any(run['bidi-level'] % 2 == 1 for run in runs if run['script'] == 'arabic'), name
            if name == 'arabic-mixed':
                technical = [run for run in runs if run['font']['description'].startswith('JetBrains Mono')]
                assert technical and all(run['bidi-level'] % 2 == 0 for run in technical), 'technical bidi order'
            results.append({'name': name, 'status': 'passed', 'missing_glyphs': 0,
                            'fonts': sorted({run['font']['description'] for run in runs})})
finally:
    ft.FT_Done_FreeType(library)
report = {'status': 'passed', 'renderer': 'FreeType + Pango (native, not browser)',
          'woff2_faces_loaded': len(manifest['assets']), 'cases': results,
          'limitation': 'CSS, browser reflow and interaction are not qualified by these native shaping checks.'}
(OUTPUT / 'native-font-results.json').write_text(json.dumps(report, indent=2) + '\n')
print(json.dumps(report, indent=2))
