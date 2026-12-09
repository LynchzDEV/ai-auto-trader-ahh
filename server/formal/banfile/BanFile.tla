---- MODULE BanFile ----
\* Shared Binance ban file used by every paper desk on the box (pdesk/binance_ban.json).
\* Three processes (two Go desks, one pdesk) call Binance, get 418 "banned until u", and record u.
\* Rules:
\*   NoCallDuringBan  - no process sends a request while the file already records an active ban
\*   NoShrink         - a write never lowers the recorded ban time ("the ban only ever extends")
\* GoMode:  "cache"  = pre-fix Go (3 s in-memory copy, compare-with-copy write)
\*          "locked" = fixed Go (read the file before each call, flock'd read-compare-write)
\* PyMode:  "reread" = pdesk as deployed (reads the file, compare-with-file write, no lock)
\*          "locked" = pdesk with the same flock (proposed in the PR mirror)
EXTENDS Naturals
CONSTANTS GoMode, PyMode, MaxT
Procs == {"go1", "go2", "py"}
VARIABLES now, f, cache, pc, seen, lock, shrunk, earlycall
vars == <<now, f, cache, pc, seen, lock, shrunk, earlycall>>

Mode(p) == IF p = "py" THEN PyMode ELSE GoMode
Belief(p) == IF Mode(p) = "cache" THEN cache[p] ELSE f

Init == /\ now = 0 /\ f = 0
        /\ cache = [p \in Procs |-> 0] /\ seen = [p \in Procs |-> 0]
        /\ pc = [p \in Procs |-> "idle"] /\ lock = "none"
        /\ shrunk = FALSE /\ earlycall = FALSE

\* Old Go: the in-memory copy is refreshed from the file at some point (every 3 s).
RefreshCache(p) == /\ Mode(p) = "cache" /\ cache[p] # f
                   /\ cache' = [cache EXCEPT ![p] = f]
                   /\ UNCHANGED <<now, f, pc, seen, lock, shrunk, earlycall>>

\* A process that believes there is no ban sends a request; Binance answers 418 banned until u.
Call(p) == /\ pc[p] = "idle" /\ Belief(p) <= now /\ now < MaxT
           /\ earlycall' = (earlycall \/ f > now)
           /\ \E u \in (now + 1)..MaxT : seen' = [seen EXCEPT ![p] = u]
           /\ pc' = [pc EXCEPT ![p] = "got418"]
           /\ UNCHANGED <<now, f, cache, lock, shrunk>>

Write(p, v) == /\ f' = v /\ shrunk' = (shrunk \/ v < f)

\* cache mode: compare with the in-memory copy, write (one in-process step)
RecordCache(p) == /\ Mode(p) = "cache" /\ pc[p] = "got418"
                  /\ IF seen[p] > cache[p] THEN Write(p, seen[p]) ELSE UNCHANGED <<f, shrunk>>
                  /\ cache' = [cache EXCEPT ![p] = IF seen[p] > cache[p] THEN seen[p] ELSE cache[p]]
                  /\ pc' = [pc EXCEPT ![p] = "idle"]
                  /\ UNCHANGED <<now, seen, lock, earlycall>>

\* reread mode: read the file, then (another step) compare with what was read and write
ReadFile(p) == /\ Mode(p) = "reread" /\ pc[p] = "got418"
               /\ cache' = [cache EXCEPT ![p] = f] /\ pc' = [pc EXCEPT ![p] = "read"]
               /\ UNCHANGED <<now, f, seen, lock, shrunk, earlycall>>
WriteAfterRead(p) == /\ pc[p] = "read"
                     /\ IF seen[p] > cache[p] THEN Write(p, seen[p]) ELSE UNCHANGED <<f, shrunk>>
                     /\ pc' = [pc EXCEPT ![p] = "idle"]
                     /\ UNCHANGED <<now, cache, seen, lock, earlycall>>

\* locked mode: flock, read-compare-write, unlock
Acquire(p) == /\ Mode(p) = "locked" /\ pc[p] = "got418" /\ lock = "none"
              /\ lock' = p /\ pc' = [pc EXCEPT ![p] = "locked"]
              /\ UNCHANGED <<now, f, cache, seen, shrunk, earlycall>>
LockedWrite(p) == /\ pc[p] = "locked"
                  /\ IF seen[p] > f THEN Write(p, seen[p]) ELSE UNCHANGED <<f, shrunk>>
                  /\ lock' = "none" /\ pc' = [pc EXCEPT ![p] = "idle"]
                  /\ UNCHANGED <<now, cache, seen, earlycall>>

Tick == now < MaxT /\ now' = now + 1 /\ UNCHANGED <<f, cache, pc, seen, lock, shrunk, earlycall>>
Done == now = MaxT /\ UNCHANGED vars

Next == \/ Tick \/ Done
        \/ \E p \in Procs : RefreshCache(p) \/ Call(p) \/ RecordCache(p) \/ ReadFile(p)
                            \/ WriteAfterRead(p) \/ Acquire(p) \/ LockedWrite(p)

NoCallDuringBan == ~earlycall
NoShrink == ~shrunk
TypeOK == f \in 0..MaxT /\ lock \in Procs \cup {"none"}
====
