import asyncio, websockets, time, json
URLS = [
 "wss://fstream.binance.com/ws/btcusdt@aggTrade",
 "wss://fstream.binance.com:443/stream?streams=!markPrice@arr@1s/btcusdt@kline_1m",
 "wss://fstream.binance.com/ws/!forceOrder@arr",
 "wss://fstream.binance.com/ws/!miniTicker@arr",
 "wss://fstream.binance.com/market/ws/btcusdt@aggTrade",
 "wss://fstream.binance.com/public/ws/btcusdt@bookTicker",
 "wss://stream.binance.com:9443/ws/btcusdt@trade",
 "wss://stream.binance.com:443/ws/btcusdt@trade",
 "wss://data-stream.binance.vision/ws/btcusdt@trade",
 "wss://fx-ws.gateio.ws/v4/ws/usdt",
]
async def t(u):
    t0=time.time()
    try:
        async with websockets.connect(u, open_timeout=10) as ws:
            if "gateio" in u:
                await ws.send(json.dumps({"time":int(time.time()),"channel":"futures.trades","event":"subscribe","payload":["BTC_USDT"]}))
            n=0
            try:
                while time.time()-t0<8:
                    m=await asyncio.wait_for(ws.recv(),timeout=8); n+=1
            except asyncio.TimeoutError: pass
            return f"OK  {u}  msgs_in_8s={n} sample={str(m)[:90] if n else ''}"
    except Exception as e:
        return f"ERR {u}  {type(e).__name__}: {str(e)[:120]}"
async def main():
    for r in await asyncio.gather(*[t(u) for u in URLS]): print(r)
asyncio.run(main())
