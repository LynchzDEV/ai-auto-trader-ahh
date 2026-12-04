"""Builds deploy-js/deploy.js for the Cloudflare MCP `execute` tool: uploads the static UI as Worker assets and the
Worker script. Usage: ACCESS_AUD=... make_deploy.py [static_root] [worker.js]. Defaults: ../ui-v2-static (the React SPA
built from ../ui-v2 with `npm run build`) and ./worker.js. Rollback: point both at a backup (old static dir + old worker.js)."""
import base64, json, os, mimetypes, sys
mimetypes.add_type("application/manifest+json", ".webmanifest")
from blake3 import blake3
from pathlib import Path
root = os.path.abspath(sys.argv[1]) if len(sys.argv) > 1 else "/home/box/ahh-ops/grok-desk/ui-v2-static"
worker_path = os.path.abspath(sys.argv[2]) if len(sys.argv) > 2 else "/home/box/ahh-ops/grok-desk/cf-worker/worker.js"
skip_exact = {"og-image.png", "sitemap.xml", "robots.txt", "browserconfig.xml"}
files = {}
for dp, _, fs in os.walk(root):
    for f in fs:
        if f in skip_exact or f.startswith("mstile-"):
            continue
        p = os.path.join(dp, f)
        rel = "/" + os.path.relpath(p, root)
        data = open(p, "rb").read()
        b64 = base64.b64encode(data).decode()
        ext = os.path.splitext(f)[1].lstrip(".")
        h = blake3((b64 + ext).encode()).hexdigest()[:32]
        ct = mimetypes.guess_type(f)[0] or "application/octet-stream"
        files[rel] = dict(hash=h, size=len(data), b64=b64, ct=ct)
cfg = dict(files={k: dict(hash=v["hash"], size=v["size"], b64=v["b64"], ct=v["ct"]) for k, v in files.items()},
           worker=open(worker_path).read(),
           aud=os.environ["ACCESS_AUD"]  # do not hardcode; set ACCESS_AUD when deploying)
js = "async () => {\nconst CFG = " + json.dumps(cfg) + ";\n" + r'''
const log = [];
const A = `/accounts/${accountId}`;
const manifest = {};
for (const [p, f] of Object.entries(CFG.files)) manifest[p] = {hash: f.hash, size: f.size};
const sess = (await cloudflare.request({method:'POST', path:`${A}/workers/scripts/grokdesk-ui/assets-upload-session`, body:{manifest}})).result;
let jwt = sess.jwt;
const byHash = {}; for (const f of Object.values(CFG.files)) byHash[f.hash] = f;
for (const bucket of (sess.buckets || [])) {
  const fd = new FormData();
  for (const h of bucket) fd.append(h, new Blob([byHash[h].b64], {type: byHash[h].ct}), h);
  const r = await cloudflare.request({method:'POST', path:`${A}/workers/assets/upload`, query:{base64:true}, headers:{Authorization:'Bearer ' + jwt}, body: fd});
  if (r.result && r.result.jwt) jwt = r.result.jwt;
}
log.push('assets buckets ' + (sess.buckets || []).length);
let migrations = {new_tag:'v1', new_sqlite_classes:['SnapshotDO']};
try {
  const st = await cloudflare.request({method:'GET', path:`${A}/workers/scripts/grokdesk-ui/settings`});
  const tag = st.result && (st.result.migration_tag || st.result.script_tags);
  if (tag === 'v1' || (st.result && st.result.bindings && st.result.bindings.some(b => b.type==='durable_object_namespace' && b.class_name==='SnapshotDO'))) {
    migrations = undefined;
    log.push('migrations already applied, skipping');
  }
} catch (e) { log.push('settings peek: ' + String(e.message||e).slice(0,120)); }
const meta = {
  main_module: 'worker.js', compatibility_date: '2026-11-01',
  assets: {jwt, config: {not_found_handling: 'single-page-application', run_worker_first: true}},
  bindings: [
    {type:'assets', name:'ASSETS'},
    {type:'durable_object_namespace', name:'SNAP', class_name:'SnapshotDO'},
    {type:'inherit', name:'INGEST_SECRET'},
    {type:'plain_text', name:'ACCESS_AUD', text: CFG.aud},
  ],
};
if (migrations) meta.migrations = migrations;
const form = new FormData();
form.append('metadata', new Blob([JSON.stringify(meta)], {type:'application/json'}));
form.append('worker.js', new Blob([CFG.worker], {type:'application/javascript+module'}), 'worker.js');
const s = await cloudflare.request({method:'PUT', path:`${A}/workers/scripts/grokdesk-ui`, body: form});
log.push('script ' + (s.success ? 'ok' : JSON.stringify(s.errors)));
return log;
}'''
out = Path("/home/box/ahh-ops/grok-desk/cf-worker/deploy-js")
out.mkdir(exist_ok=True)
(out / "deploy.js").write_text(js)
os.chmod(out / "deploy.js", 0o600)
print(len(js), len(files))
