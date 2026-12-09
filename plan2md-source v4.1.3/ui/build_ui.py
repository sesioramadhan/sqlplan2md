#!/usr/bin/env python3
"""Assemble index.html = template.html + inlined woff2 fonts + original plan2md script (unchanged)."""
import base64, pathlib
here = pathlib.Path(__file__).parent
def b64(p): return base64.b64encode((here/'fonts'/p).read_bytes()).decode()
faces = f"""
@font-face{{font-family:'Bricolage Grotesque';font-weight:600 800;font-style:normal;font-display:swap;src:url(data:font/woff2;base64,{b64('bric.woff2')}) format('woff2')}}
@font-face{{font-family:'DM Sans';font-weight:400 700;font-style:normal;font-display:swap;src:url(data:font/woff2;base64,{b64('dmsans.woff2')}) format('woff2')}}
@font-face{{font-family:'DM Mono';font-weight:400;font-style:normal;font-display:swap;src:url(data:font/woff2;base64,{b64('dmmono-400.woff2')}) format('woff2')}}
@font-face{{font-family:'DM Mono';font-weight:500;font-style:normal;font-display:swap;src:url(data:font/woff2;base64,{b64('dmmono-500.woff2')}) format('woff2')}}
"""
script = (here/'app.js.html').read_text(encoding='utf-8')
t = (here/'template.html').read_text(encoding='utf-8')
assert '/*FONTS*/' in t and '<!--SCRIPT-->' in t
out = t.replace('/*FONTS*/', faces).replace('<!--SCRIPT-->', script)
(here/'index.html').write_text(out, encoding='utf-8', newline='\n')
print('index.html', len(out.encode('utf-8')), 'bytes')
