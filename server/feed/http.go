package feed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const userAgent = "passive-income-ahh/paper"

// ErrUnavailable means a source cannot serve this host or this month.
var ErrUnavailable = errors.New("source unavailable")

// HTTPStatusError is a non-200 response.
type HTTPStatusError struct {
	Status int
	URL    string
	Body   string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("GET %s: HTTP %d", e.URL, e.Status)
}

func (e *HTTPStatusError) Unwrap() error {
	if e.Status == http.StatusNotFound || e.Status == http.StatusForbidden || e.Status == 451 {
		return ErrUnavailable
	}
	return nil
}

var defaultHTTP = &http.Client{Timeout: 45 * time.Second}

func getBytes(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	if client == nil {
		client = defaultHTTP
	}
	var last error
	for attempt := 0; attempt < 6; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt) * 800 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", userAgent)
		req.Header.Set("Accept", "application/json, text/csv, application/zip, */*")
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		resp.Body.Close()
		if readErr != nil {
			last = readErr
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return body, nil
		}
		snippet := string(body)
		if len(snippet) > 180 {
			snippet = snippet[:180]
		}
		herr := &HTTPStatusError{Status: resp.StatusCode, URL: url, Body: snippet}
		if resp.StatusCode == 429 || resp.StatusCode == 418 || resp.StatusCode >= 500 {
			last = herr
			continue
		}
		return nil, herr
	}
	return nil, last
}
