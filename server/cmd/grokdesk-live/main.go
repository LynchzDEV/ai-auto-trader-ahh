// Command grokdesk-live runs one grokdesk rules desk against a real Binance USDT-M futures account.
//
//	grokdesk-live run    --config live-c.json   run the desk (DRY_RUN unless DRY_RUN=0 and the LIVE_GO file exists)
//	grokdesk-live check  --config live-c.json   read-only account check (signed GETs only; needs the keys)
//	grokdesk-live status --config live-c.json   print state/live-status.json
//
// Keys come only from the environment (BINANCE_API_KEY / BINANCE_API_SECRET, from a chmod 600 .env that the
// owner fills). They are never read in DRY_RUN, never logged, never written anywhere.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"auto-trader-ahh/grokdesk"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: grokdesk-live <run|check|status|plan|testorder|leftovers|flatten-leftovers|snapshot> --config live-c.json")
		os.Exit(2)
	}
	cmd := os.Args[1]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	cfgPath := fs.String("config", "live-c.json", "desk config")
	sym := fs.String("symbol", "BTCUSDT", "plan: symbol")
	side := fs.String("side", "long", "plan: long|short")
	sl := fs.Float64("sl-pct", 1.5, "plan: stop distance in percent")
	eq := fs.Float64("equity", 150, "plan: account equity")
	_ = fs.Parse(os.Args[2:])
	cfg, err := grokdesk.LoadConfig(*cfgPath)
	if err != nil {
		fatal(err)
	}
	// Only the exact value "0" turns DRY_RUN off. Unset, "1", "true", "" and typos all stay dry.
	dry := os.Getenv("DRY_RUN") != "0"
	// BINANCE_ENV: testnet (default, fake money, order host demo-fapi.binance.com) or live (real money).
	env := os.Getenv("BINANCE_ENV")
	if env == "" {
		env = "testnet"
	}
	if env != "testnet" && env != "live" {
		fatal(fmt.Errorf("BINANCE_ENV must be testnet or live, got %q", env))
	}
	testnet := env == "testnet"
	orderBase := "https://fapi.binance.com"
	if testnet {
		orderBase = os.Getenv("BINANCE_TESTNET_URL")
		if orderBase == "" {
			orderBase = "https://demo-fapi.binance.com"
		}
	}
	gate := grokdesk.LiveGate{DryRun: dry, GoFile: cfg.Live.GoFile, Testnet: testnet}
	lg := log.New(os.Stderr, "", log.LstdFlags|log.LUTC)

	switch cmd {
	case "status":
		b, err := os.ReadFile(filepath.Join(cfg.OpsDir, "state", "live-status.json"))
		if err != nil {
			fatal(err)
		}
		os.Stdout.Write(b)
	case "check":
		key, sec := os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_API_SECRET")
		if key == "" || sec == "" {
			fatal(fmt.Errorf("BINANCE_API_KEY / BINANCE_API_SECRET are not set"))
		}
		c := grokdesk.NewLiveClient(key, sec, grokdesk.LiveGate{DryRun: true}) // DryRun gate: no mutating call can be sent
		c.Base = orderBase
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		out := map[string]any{"key_present": true, "env": env, "order_host": orderBase}
		if err := c.SyncTime(ctx); err != nil {
			fatal(fmt.Errorf("time sync: %w", err))
		}
		dual, err := c.DualSide(ctx)
		must("position mode", err)
		multi, err := c.MultiAssets(ctx)
		must("asset mode", err)
		acct, err := c.Account(ctx)
		must("account", err)
		pos, err := c.Positions(ctx)
		must("positions", err)
		out["one_way_mode"] = !dual
		out["single_asset_mode"] = !multi
		out["futures_margin_balance"] = acct.MarginBalance
		out["futures_available"] = acct.Available
		out["open_positions"] = len(pos)
		capital := acct.MarginBalance
		if capital > grokdesk.LiveHardCapitalCapUSDT {
			capital = grokdesk.LiveHardCapitalCapUSDT
		}
		out["capital_used"] = capital
		ok := !dual && !multi && len(pos) == 0 && acct.MarginBalance > 0
		out["ready"] = ok
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		if !ok {
			os.Exit(1)
		}
	case "plan":
		// plan --symbol XUSDT --side long|short --sl-pct 1.5 [--equity 150]: sizes a hypothetical entry from public data only.
		c := grokdesk.NewLiveClient("", "", grokdesk.LiveGate{DryRun: true})
		if cfg.BaseURL != "" && cfg.BaseURL != "https://www.binance.com" {
			c.Base = cfg.BaseURL
		}
		p, err := grokdesk.DemoPlan(context.Background(), c, cfg, *sym, *side, *sl, *eq)
		if err != nil {
			fatal(err)
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(p)
	case "leftovers":
		key, sec := os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_API_SECRET")
		if key == "" || sec == "" {
			fatal(fmt.Errorf("BINANCE_API_KEY / BINANCE_API_SECRET are not set"))
		}
		c := grokdesk.NewLiveClient(key, sec, grokdesk.LiveGate{DryRun: true, Testnet: testnet}) // DryRun: no mutating call
		c.Base = orderBase
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()
		if err := c.SyncTime(ctx); err != nil {
			fatal(err)
		}
		pos, algos, orders, err := grokdesk.Leftovers(ctx, c)
		out := map[string]any{"env": env, "order_host": orderBase, "positions": pos, "open_algo_orders": algos, "open_orders": orders, "clean": len(pos) == 0 && len(algos) == 0 && len(orders) == 0}
		if err != nil {
			out["error"] = err.Error()
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		if err != nil || len(pos) > 0 || len(algos) > 0 || len(orders) > 0 {
			os.Exit(1)
		}
	case "flatten-leftovers":
		if !testnet || dry {
			fatal(fmt.Errorf("flatten-leftovers needs BINANCE_ENV=testnet and DRY_RUN=0"))
		}
		key, sec := os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_API_SECRET")
		if key == "" || sec == "" {
			fatal(fmt.Errorf("BINANCE_API_KEY / BINANCE_API_SECRET are not set"))
		}
		c := grokdesk.NewLiveClient(key, sec, gate)
		c.Base = orderBase
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := c.SyncTime(ctx); err != nil {
			fatal(err)
		}
		if err := grokdesk.FlattenLeftovers(ctx, c, gate, os.Stdout); err != nil {
			fatal(err)
		}
	case "snapshot":
		b, err := grokdesk.WriteUISnapshot(cfg)
		if err != nil {
			fatal(err)
		}
		os.Stdout.Write(b)
		if len(b) == 0 || b[len(b)-1] != '\n' {
			fmt.Println()
		}
	case "testorder":
		// testorder [--symbol BTCUSDT]: one tiny real order on the TESTNET through the full stop/close path.
		if !testnet || dry {
			fatal(fmt.Errorf("testorder needs BINANCE_ENV=testnet and DRY_RUN=0"))
		}
		key, sec := os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_API_SECRET")
		if key == "" || sec == "" {
			fatal(fmt.Errorf("BINANCE_API_KEY / BINANCE_API_SECRET are not set"))
		}
		c := grokdesk.NewLiveClient(key, sec, gate)
		c.Base = orderBase
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		if err := c.SyncTime(ctx); err != nil {
			fatal(err)
		}
		if err := grokdesk.TestnetSmoke(ctx, c, gate, *sym, os.Stdout); err != nil {
			fatal(err)
		}
	case "run":
		key, sec := "", ""
		if !dry {
			key, sec = os.Getenv("BINANCE_API_KEY"), os.Getenv("BINANCE_API_SECRET")
			if key == "" || sec == "" {
				fatal(fmt.Errorf("DRY_RUN=0 but BINANCE_API_KEY / BINANCE_API_SECRET are not set"))
			}
		}
		os.Unsetenv("BINANCE_API_KEY")
		os.Unsetenv("BINANCE_API_SECRET")
		client := grokdesk.NewLiveClient(key, sec, gate)
		// DRY_RUN reads real exchange rules from production; DRY_RUN=0 talks to the host of BINANCE_ENV.
		client.Base = "https://fapi.binance.com"
		if cfg.BaseURL != "" && cfg.BaseURL != "https://www.binance.com" {
			client.Base = cfg.BaseURL
		}
		if !dry {
			client.Base = orderBase
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := client.SyncTime(ctx); err != nil {
			fatal(fmt.Errorf("binance time sync: %w", err))
		}
		d, err := grokdesk.Open(cfg, lg)
		if err != nil {
			fatal(err)
		}
		if err := d.EnableLive(client, cfg.Live, gate, dry); err != nil {
			fatal(err)
		}
		d.Live.Sent = client.Sent.Load
		if !dry && testnet && cfg.Scanner.OrderExchangeOnly {
			// The testnet lists fewer coins: the scanner ranks only coins tradable there.
			d.Tradable = client.TradableSet
		}
		if err := d.Live.Preflight(ctx, d); err != nil {
			fatal(err)
		}
		mode := "DRY_RUN (no orders can be sent)"
		if !dry && testnet {
			mode = "TESTNET (fake money, orders go to " + orderBase + ")"
		} else if !dry {
			mode = "LIVE REAL MONEY (orders need the LIVE_GO file)"
		}
		lg.Printf("grokdesk-live %s starting: %s, capital cap %.0f USDT, kill %.2f, max leverage %dx, base %s", cfg.Name, mode,
			cfg.Live.CapitalCapUSDT, cfg.Live.KillEquityUSDT, cfg.Live.MaxLeverage, client.Base)
		if err := d.Run(ctx); err != nil {
			fatal(err)
		}
	default:
		fatal(fmt.Errorf("unknown command %q", cmd))
	}
}

func must(what string, err error) {
	if err != nil {
		fatal(fmt.Errorf("%s: %w", what, err))
	}
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %v\n", err)
	os.Exit(1)
}
