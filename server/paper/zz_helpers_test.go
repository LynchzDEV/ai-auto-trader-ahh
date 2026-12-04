package paper

import "time"

func timeUTC(ts int64) time.Time { return time.UnixMilli(ts).UTC() }
