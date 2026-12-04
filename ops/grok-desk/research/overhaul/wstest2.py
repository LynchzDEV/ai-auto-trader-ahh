import asyncio, websockets, time
URLS = [
 "wss://fstream.binance.com/market/stream?streams=!markPrice@arr@1s",
 "wss://fstream.binance.com/market/stream?streams=btcusdt@kline_1m",
 "wss://fstream.binance.com/market/ws/!forceOrder@arr",
 "wss://fstream.binance.com/market/ws/!miniTicker@arr",
 "wss://fstream.binance.com/market/ws/!ticker@arr",
 "wss://fstream.binance.com/public/ws/btcusdt@depth5@100ms",
 "wss://fstream.binance.com/market/stream?streams=btcusdt@kline_15m/ethusdt@kline_15m/solusdt@aggTrade",
]
async def t(u):
    t0=time.time(); n=0; m=''
    try:
        async with websockets.connect(u, open_timeout=10, max_size=None) as ws:
            try:
                while time.time()-t0<20:
                    m=await asyncio.wait_for(ws.recv(),timeout=20); n+=1
            except asyncio.TimeoutError: pass
            return f"OK  {u}  msgs_in_20s={n} sample={str(m)[:100]}"
    except Exception as e:
        return f"ERR {u}  {type(e).__name__}: {str(e)[:120]}"
async def main():
    for r in await asyncio.gather(*[t(u) for u in URLS]): print(r)
asyncio.run(main())
