# Generates all.html, desk.html, versions.html and notfound.html from style.css + common.js + the page scripts.
# Run before build_worker.py (build_worker.py runs it for you). Each page is one self-contained file:
# no framework, no external requests.
import os
H = os.path.dirname(os.path.abspath(__file__))
rd = lambda f: open(os.path.join(H, f)).read().rstrip("\n")
css, common = rd("style.css"), rd("common.js")
PAGES = {
    "all.html": ("Paper desks", "overview.js"),
    "desk.html": ("Paper desk", "desk.js"),
    "versions.html": ("Versions - Paper desks", "versions.js"),
    "notfound.html": ("Not found - Paper desks", None),
}
NF = '<div class="title">Page not found</div><div class="err">There is nothing at this address. <a href="/grokdesk/all" style="text-decoration:underline">Go to the overview</a>.</div>'
for out, (title, js) in PAGES.items():
    body = '<div class="err">Loading...</div>' if js else NF
    scripts = "<script>\n" + common + "\n</script>\n<script>\n" + rd(js) + "\n</script>" if js else ""
    html = """<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#fafaf8" media="(prefers-color-scheme: light)"><meta name="theme-color" content="#0e0e0f" media="(prefers-color-scheme: dark)">
<meta name="robots" content="noindex">
<title>%s</title>
<link rel="icon" href="/icon.svg" type="image/svg+xml">
<style>
%s
</style></head>
<body>
<div class="wrap">
<header><div class="brand">Paper desks</div><nav id="nav"><a href="/grokdesk/all">Overview</a><a href="/grokdesk/versions">Versions</a></nav></header>
<main id="app">%s</main>
<div class="err" id="err"></div>
<div class="foot" id="foot"></div>
</div>
%s
</body></html>
""" % (title, css, body, scripts)
    open(os.path.join(H, out), "w").write(html)
    print(out, len(html), "bytes")
