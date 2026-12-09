// Command grokdesk runs the AI-decided paper desk. Paper only: it has no exchange keys and no order path.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"auto-trader-ahh/grokdesk"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: grokdesk <run|once|status|rules-scan|serve|kill|unkill> --config desk.json")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	defCfg := os.Getenv("GROKDESK_CONFIG")
	if defCfg == "" {
		defCfg = "/home/box/ahh-ops/grok-desk/desk.json"
	}
	cfgPath := fs.String("config", defCfg, "desk config (default $GROKDESK_CONFIG)")
	_ = fs.Bool("json", false, "accepted for compatibility; status is always JSON")
	addr := fs.String("addr", "127.0.0.1:8088", "serve: listen address (use :8088 to allow other machines on the LAN)")
	static := fs.String("static", "", "serve: built client directory (client/dist) to host the UI")
	liveMarks := fs.Bool("live-marks", true, "serve: mark open positions to public Binance mark prices")
	markEvery := fs.Duration("mark-interval", 5*time.Second, "serve: minimum time between mark price fetches")
	_ = fs.Parse(os.Args[2:])
	for _, k := range []string{"LIVE_TRADING", "BINANCE_API_KEY", "BINANCE_SECRET_KEY", "OPENROUTER_API_KEY"} {
		os.Unsetenv(k)
	}
	cfg, err := grokdesk.LoadConfig(*cfgPath)
	if err != nil {
		fatal(err)
	}
	switch cmd {
	case "status":
		st, err := grokdesk.Status(cfg)
		if err != nil {
			fatal(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(st)
	case "run", "once":
		lg := log.New(os.Stderr, "", log.LstdFlags|log.LUTC)
		d, err := grokdesk.Open(cfg, lg)
		if err != nil {
			fatal(err)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if cmd == "once" {
			if err := d.Cycle(ctx); err != nil {
				fatal(err)
			}
			return
		}
		lg.Printf("grokdesk %s starting: paper only, equity %.0f, cycle %dm", cfg.Name, cfg.InitialEquity, cfg.CycleMinutes)
		if err := d.Run(ctx); err != nil {
			fatal(err)
		}
	case "rules-scan":
		lg := log.New(os.Stderr, "", log.LstdFlags|log.LUTC)
		d, err := grokdesk.OpenReadOnly(cfg, lg)
		if err != nil {
			fatal(err)
		}
		sigs, err := d.RulesScan(context.Background())
		if err != nil {
			fatal(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(sigs)
	case "serve":
		opts := grokdesk.ServeOptions{StaticDir: *static, MarkInterval: *markEvery}
		if *liveMarks {
			opts.Marks = grokdesk.PublicMarks(cfg)
		}
		if opts.StaticDir != "" {
			if _, err := os.Stat(filepath.Join(opts.StaticDir, "index.html")); err != nil {
				fatal(fmt.Errorf("--static %s: no index.html (run npm run build in client/)", opts.StaticDir))
			}
		}
		srv := &http.Server{Addr: *addr, Handler: grokdesk.NewViewServer(cfg, opts).Handler(), ReadHeaderTimeout: 10 * time.Second}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		go func() {
			<-ctx.Done()
			sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(sctx)
		}()
		host := *addr
		if strings.HasPrefix(host, ":") {
			host = "localhost" + host
		}
		ui := "API only"
		if opts.StaticDir != "" {
			ui = "http://" + host + "/grokdesk"
		}
		log.Printf("grokdesk serve (read-only) desk=%s ops=%s on %s; UI: %s; API: http://%s/api/grokdesk/snapshot", cfg.Name, cfg.OpsDir, *addr, ui, host)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fatal(err)
		}
	case "btc-trend":
		// dry run of rules.btc_trend_size: reads BTC 1h klines (one call, ban-aware), prints the multipliers, trades nothing.
		lg := log.New(os.Stderr, "", log.LstdFlags|log.LUTC)
		d, err := grokdesk.OpenReadOnly(cfg, lg)
		if err != nil {
			fatal(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(d.BTCTrendDryRun(context.Background()))
	case "kill":
		if err := os.WriteFile(cfg.KillFile, []byte("manual\n"), 0o644); err != nil {
			fatal(err)
		}
		fmt.Println("kill file written; the desk refuses entries (flatten with CLOSE decisions or restart after unkill)")
	case "unkill":
		if err := grokdesk.Unkill(cfg); err != nil {
			fatal(err)
		}
		fmt.Println("kill cleared (file, ledger latch, drawdown peak reset). Restart the desk if it is running.")
	default:
		fatal(fmt.Errorf("unknown command %q", cmd))
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
