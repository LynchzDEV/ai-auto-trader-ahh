import sys, pickle; sys.path.insert(0,"/workspace/ahh-bt/fast"); sys.path.insert(0,"/workspace/ahh-bt")
import os; os.chdir("/workspace/ahh-bt")
from common import *
import heapq
A,B=base()
tr=merge(A,B)
pickle.dump(tr,open("/workspace/overhaul/wick_trades.pkl","wb"))
for risk in (0.02,0.03):
  for per,name in ((IS,"IS"),(OOS,"OOS")):
    print(name,risk,fmt(pf(tr,per,risk=risk)))
print("FEE",engine.FEE,"SLIP",engine.SLIP)
