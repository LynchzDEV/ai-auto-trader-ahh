import json,sys
from dl import run
need=json.load(open("data/need_5m.json"))
run([("klines",s,"5m",m) for s,m in need],32)
run([("funding",s,"",m) for s,m in need],32)
