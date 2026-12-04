package grokdesk

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// Shared Binance ban / back-off state, one JSON file used by every paper desk on the box (Go desks and pdesk).
// Format: {"until": <unix ms>, "code": 418, "at": "...", "body": "..."}. Requests made during a Binance
// ban extend it, so every desk reads this file before each Binance call and writes it on a 418/429.
func banFilePath() string {
	if p := os.Getenv("GROKDESK_BAN_FILE"); p != "" {
		return p
	}
	return "/home/box/ahh-ops/grok-desk/pdesk/binance_ban.json"
}

var (
	banMu    sync.Mutex
	banCache time.Time
	banRead  time.Time
)

func sharedBanUntil() time.Time {
	banMu.Lock()
	defer banMu.Unlock()
	return readBanLocked()
}

// readBanLocked reads the file on every call (it is a few bytes). A cached copy let a desk call Binance for
// up to 3 s after another desk recorded a ban, and let a stale cache overwrite a longer ban with a shorter one.
func readBanLocked() time.Time {
	banRead = time.Now()
	var v struct {
		Until int64 `json:"until"`
	}
	if b, err := os.ReadFile(banFilePath()); err == nil && json.Unmarshal(b, &v) == nil && v.Until > 0 {
		banCache = time.UnixMilli(v.Until)
	} else {
		banCache = time.Time{}
	}
	return banCache
}

var banUntilRe = regexp.MustCompile(`banned until (\d{10,13})`)

func sharedBanRecord(code int, body, retryAfter string) {
	until := time.Now().Add(2 * time.Minute)
	if mm := banUntilRe.FindStringSubmatch(body); mm != nil {
		if v, err := strconv.ParseInt(mm[1], 10, 64); err == nil {
			if len(mm[1]) <= 10 { // seconds, not milliseconds
				v *= 1000
			}
			if u := time.UnixMilli(v).Add(5 * time.Second); u.After(until) {
				until = u
			}
		}
	} else if ra, err := strconv.Atoi(retryAfter); err == nil && ra > 0 {
		until = time.Now().Add(time.Duration(ra+5) * time.Second)
	} else if code == 429 {
		until = time.Now().Add(90 * time.Second)
	}
	banMu.Lock()
	defer banMu.Unlock()
	unlock := lockBanFile() // cross-process read-compare-write (main/hf/fast often get the same 418 together)
	defer unlock()
	if until.After(readBanLocked()) { // compare with the file, not a cached copy: the ban only ever extends
		banCache, banRead = until, time.Now()
		b, _ := json.Marshal(map[string]any{"until": until.UnixMilli(), "code": code, "at": time.Now().Format(time.RFC3339), "body": trunc(body, 160), "by": "go-desk"})
		// unique temp name: pdesk and the other Go desks write the same file
		if f, err := os.CreateTemp(filepath.Dir(banFilePath()), ".binance_ban-*.tmp"); err == nil {
			_, werr := f.Write(b)
			cerr := f.Close()
			if werr == nil && cerr == nil {
				_ = os.Chmod(f.Name(), 0o644)
				if os.Rename(f.Name(), banFilePath()) == nil {
					return
				}
			}
			os.Remove(f.Name())
		}
	}
}
