// Command grokdesk runs the AI-decided paper desk. Paper only: it has no exchange keys and no order path.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"auto-trader-ahh/grokdesk"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: grokdesk <run|once|status|rules-scan|kill|unkill> --config desk.json")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	cfgPath := fs.String("config", "/home/box/ahh-ops/grok-desk/desk.json", "desk config")
	_ = fs.Bool("json", false, "accepted for compatibility; status is always JSON")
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
