#!/usr/bin/env python3
"""Regenerates src/all.html, src/versions.html and src/desk.html (src/gen_pages.py) and embeds
src/hf.html, src/all.html, src/versions.html and src/desk.html into worker.js as HF_PAGE,
ALL_PAGE, VERSIONS_PAGE and DESK_PAGE (run after editing any of them)."""
import json, os, re, subprocess, sys
H = os.path.dirname(os.path.abspath(__file__))
subprocess.run([sys.executable, os.path.join(H, "src", "gen_pages.py")], check=True)
w = open(os.path.join(H, "worker.js")).read()
for const, f in (("HF_PAGE", "hf.html"), ("ALL_PAGE", "all.html"), ("VERSIONS_PAGE", "versions.html"), ("DESK_PAGE", "desk.html")):
    page = open(os.path.join(H, "src", f)).read()
    line = "const " + const + " = " + json.dumps(page) + ";"
    if re.search(r"^const " + const + r" = .*;$", w, flags=re.M):
        w = re.sub(r"^const " + const + r" = .*;$", lambda m: line, w, count=1, flags=re.M)
    else:
        w = w.replace("let memo = {", line + "\n\nlet memo = {", 1)
    print(const, len(page), "bytes embedded")
open(os.path.join(H, "worker.js"), "w").write(w)
