// Read-only client for `grokdesk serve` (server/grokdesk/serve.go).
// In dev, vite proxies /api/grokdesk to the serve process (see vite.config.ts).
export const GROKDESK_API: string = import.meta.env.VITE_GROKDESK_API || '/api/grokdesk';

export interface DeskAccount {
  equity: number;
  ledger_equity: number;
  cash: number;
  initial_equity: number;
  realized_pnl: number;
  unrealized_pnl: number;
  net_pnl: number;
  net_pnl_pct: number;
  fees_paid: number;
  funding_paid: number;
  day_start_equity: number;
  day_pnl: number;
  day_pnl_pct: number;
  peak_equity: number;
  drawdown_pct: number;
  margin_used: number;
  open_positions: number;
  closed_trades: number;
  wins: number;
  losses: number;
  win_rate_pct: number;
  liquidations: number;
}

export interface DeskStatus {
  ledger: 'ok' | 'missing' | 'error';
  ledger_error?: string;
  ledger_updated_at?: string;
  killed: boolean;
  kill_file: boolean;
  kill_ledger: boolean;
  kill_reason?: string;
  halted: boolean;
  halted_until?: string;
  halt_reason?: string;
  last_cycle?: string;
  last_cycle_age_sec: number;
  last_cycle_error?: string;
  cycles: number;
  cycle_minutes: number;
  desk_stale: boolean;
  started_at?: string;
}

export interface Trail {
  activate_pct: number;
  distance_pct: number;
}

export interface DeskPosition {
  symbol: string;
  side: 'long' | 'short';
  qty: number;
  entry: number;
  mark: number;
  mark_source: 'live' | 'ledger';
  ledger_mark: number;
  leverage: number;
  margin: number;
  notional: number;
  stop: number;
  take: number;
  liquidation: number;
  unrealized_pnl: number;
  pnl_price_pct: number;
  roe_pct: number;
  peak_roe_pct: number;
  funding: number;
  entry_fee: number;
  open_time: number;
  held_mins: number;
  confidence: number;
  reason?: string;
  request_id?: string;
  trailing?: Trail;
  stop_distance_pct?: number;
}

export interface Decision {
  symbol: string;
  action: string;
  confidence: number;
  leverage?: number;
  size_pct?: number;
  sl_pct?: number;
  tp_pct?: number;
  sl?: number;
  tp?: number;
  trailing?: Trail;
  reason?: string;
}

export interface PendingEntry {
  key: string;
  request_id: string;
  decision: Decision;
  accepted_at_ms: number;
  execute_at_ms: number;
  ref_price: number;
}

export interface DeskTrade {
  symbol: string;
  side: string;
  qty: number;
  entry: number;
  exit: number;
  open_time: number;
  close_time: number;
  net_pnl: number;
  fees: number;
  funding: number;
  reason: string;
}

export interface DeskResult {
  at: string;
  request_id: string;
  symbol: string;
  action: string;
  outcome: 'executed' | 'rejected' | 'ignored' | 'pending' | 'noop' | string;
  reason: string;
  notional?: number;
  margin?: number;
  leverage?: number;
  entry?: number;
  stop?: number;
  take?: number;
}

export interface EquityPoint {
  t: number;
  equity: number;
}

export interface FileInfo {
  path: string;
  exists: boolean;
  mod_time?: string;
  age_sec: number;
}

export interface DeskSnapshot {
  generated_at: string;
  desk: string;
  paper_only: boolean;
  read_only: boolean;
  ops_dir: string;
  account: DeskAccount;
  status: DeskStatus;
  positions: DeskPosition[];
  pending_entries: PendingEntry[];
  trades: DeskTrade[];
  equity_curve: EquityPoint[];
  realized_curve: EquityPoint[];
  latest_request?: {
    request_id: string;
    created_at: string;
    expires_at: string;
    symbols: string[];
    custom_prompt?: string;
    rule_engine?: unknown;
    error?: string;
  };
  latest_decision: {
    file?: {
      request_id: string;
      decided_at: string;
      expires_at: string;
      settings?: Record<string, unknown>;
      watch?: string[];
      decisions: Decision[];
      note?: string;
    };
    error?: string;
    consumed: boolean;
    expired: boolean;
    for_latest_request: boolean;
  };
  results: DeskResult[];
  result_counts: Record<string, number>;
  settings: Record<string, number | boolean | string>;
  hard_caps: Record<string, number>;
  strategy: {
    file: string;
    custom_prompt?: string;
    coin_source?: string;
    primary_timeframe?: string;
    confirmation_timeframe?: string;
    seeds: string[];
    scanner_enabled: boolean;
    scanner_selected: string[];
    scanner_age_sec: number;
    scanner_error?: string;
    fee_bps: number;
    slippage_bps: number;
    decision_ttl_mins: number;
    accept_prev_requests: number;
  };
  marks: { enabled: boolean; at?: string; age_sec: number; source?: string; error?: string };
  files: Record<string, FileInfo>;
}

export async function fetchDeskSnapshot(signal?: AbortSignal): Promise<DeskSnapshot> {
  const res = await fetch(`${GROKDESK_API}/snapshot`, { cache: 'no-store', signal });
  if (!res.ok) {
    let msg = `HTTP ${res.status}`;
    try {
      const body = await res.json();
      if (body?.error) msg += `: ${body.error}`;
    } catch {
      // non-JSON error body
    }
    throw new Error(msg);
  }
  return res.json();
}
