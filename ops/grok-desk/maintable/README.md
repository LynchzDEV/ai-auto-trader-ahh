# Main overview: back to the previous home page (Dec 9 2026, Palm: "i like previous home page more")

Main table v2 (commit 974b5a6) was reverted on the overview page (`/grokdesk/all`). The overview is again the layout from
before v2 (box backup `ops/backups/maintable-1013`):

1. REAL MONEY box for live-c (label "REAL MONEY: live-c (5m strict + H+F legs + mirror)", full label shown, wraps), with the
   "Last changed: ..." line under it.
2. The overall chart "Race to +100%" / "Return since start": every desk's % return since its own start. Now also draws the
   real-money live-c line (red, thicker, drawn on top; full-width legend entry at the top).
3. Phone: "Desks" card carousel. Then "Standings" (paper desks).

`MainTable.tsx` (v2 grouped table) is removed. `App.tsx` is the pre-v2 copy (desktop overview back in the two-pane layout).
`pusher-box.patch` is unchanged: the pusher still sends `last_changed`, which the restored page now shows.
