package grokdesk

import (
	"encoding/json"
	"os"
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
	if time.Since(banRead) < 3*time.Second {
		return banCache
	}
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
			until = time.UnixMilli(v).Add(5 * time.Second)
		}
	} else if ra, err := strconv.Atoi(retryAfter); err == nil && ra > 0 {
		until = time.Now().Add(time.Duration(ra+5) * time.Second)
	} else if code == 429 {
		until = time.Now().Add(90 * time.Second)
	}
	banMu.Lock()
	defer banMu.Unlock()
	if until.After(banCache) {
		banCache, banRead = until, time.Now()
		b, _ := json.Marshal(map[string]any{"until": until.UnixMilli(), "code": code, "at": time.Now().Format(time.RFC3339), "body": trunc(body, 160), "by": "go-desk"})
		tmp := banFilePath() + ".tmp"
		if os.WriteFile(tmp, b, 0o644) == nil {
			os.Rename(tmp, banFilePath())
		}
	}
}
