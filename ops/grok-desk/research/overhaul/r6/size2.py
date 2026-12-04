exec(open('size.py').read().split('sets=')[0])
sets={'T15 TP2R + W5 TP2R':['T15tp2R','W5tp2R'],'T5 TP2R + T15 TP2R + W5 TP2R':['T5tp2R','T15tp2R','W5tp2R']}
for nm,ks in sets.items():
    tr=sorted([t for k in ks for t in legs[k]],key=lambda x:(x[0],-x[9])); keys={t[7] for t in tr}
    sls=np.array([t[5] for t in tr])
    for risk in (0.0035,0.005):
        for mp in (5,8):
            kw=dict(maxpos=mp,cap={k:mp for k in keys},mm=0.25,lev=20,dl=0.2,dd=0.6)
            r=[port(tr,{k:risk for k in keys},start=a,end=b,**kw) for a,b in (IS,OOS)]
            print(f'{nm:30s} risk {risk*100:.2f}% slots {mp:2d} notional med ${1000*risk/np.median(sls):.0f} (p25 ${1000*risk/np.percentile(sls,75):.0f}, p75 ${1000*risk/np.percentile(sls,25):.0f}) | IS {100*r[0]["ret"]:+6.1f}% dd {100*r[0]["mdd"]:3.0f}% {r[0]["tpd"]:5.1f}/d win {r[0]["win"]:.2f} {"KILL" if r[0]["killed"] else "    "} | OOS {100*r[1]["ret"]:+6.1f}% dd {100*r[1]["mdd"]:3.0f}% {r[1]["tpd"]:5.1f}/d win {r[1]["win"]:.2f} {"KILL" if r[1]["killed"] else ""} months OOS',' '.join(f'{100*m:+.0f}%' for m in r[1]['months']),flush=True)
print('T15 sl median %',100*np.median([t[5] for t in legs['T15tp2R']]),'W5',100*np.median([t[5] for t in legs['W5tp2R']]))
